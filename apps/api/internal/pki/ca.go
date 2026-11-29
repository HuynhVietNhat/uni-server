// Package pki implements the internal certificate authority for Agents
// (spec 7.2). The CA private key is loaded only by the Certificate Signer
// process (cmd/signer); the API uses Client to reach it and only ever holds
// the CA certificate (spec 3.2, 12.10).
package pki

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/your-org/unified-server/packages/protocol"
)

// DefaultCertificateTTL is the lifetime of Agent certificates (spec 7.2).
const DefaultCertificateTTL = 30 * 24 * time.Hour

var (
	ErrInvalidCSR   = errors.New("pki: invalid certificate signing request")
	ErrWeakKey      = errors.New("pki: CSR key type or size is not allowed")
	ErrNotAgentCert = errors.New("pki: certificate does not identify a server")
)

// CA signs Agent client certificates.
type CA struct {
	cert *x509.Certificate
	key  crypto.Signer
	now  func() time.Time
}

// LoadCA reads a PEM CA certificate and its PEM private key (PKCS#8, EC, or
// PKCS#1).
func LoadCA(certFile, keyFile string) (*CA, error) {
	cert, err := LoadCertificate(certFile)
	if err != nil {
		return nil, err
	}
	if !cert.IsCA {
		return nil, fmt.Errorf("pki: %s is not a CA certificate", certFile)
	}
	keyPEM, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, fmt.Errorf("pki: read CA key: %w", err)
	}
	key, err := parsePrivateKey(keyPEM)
	if err != nil {
		return nil, fmt.Errorf("pki: parse CA key %s: %w", keyFile, err)
	}
	return NewCA(cert, key)
}

// NewCA creates a CA from a parsed certificate and its key.
func NewCA(cert *x509.Certificate, key crypto.Signer) (*CA, error) {
	if !publicKeysEqual(cert.PublicKey, key.Public()) {
		return nil, errors.New("pki: CA key does not match the CA certificate")
	}
	return &CA{cert: cert, key: key, now: time.Now}, nil
}

// Issued describes a signed certificate.
type Issued struct {
	CertificatePEM string
	Serial         string
	NotAfter       time.Time
}

// SignAgentCSR issues a client-authentication leaf certificate for one
// server. The subject and the URI SAN are set from serverID; everything the
// CSR asks for except its public key is ignored. The CA can only issue such
// leaves: never CA or server certificates (spec 3.2).
func (ca *CA) SignAgentCSR(csrPEM string, serverID uuid.UUID, ttl time.Duration) (Issued, error) {
	csr, err := ParseCSR(csrPEM)
	if err != nil {
		return Issued{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return Issued{}, fmt.Errorf("pki: serial: %w", err)
	}
	urn := protocol.ServerURNPrefix + serverID.String()
	uri, err := url.Parse(urn)
	if err != nil {
		return Issued{}, err
	}

	now := ca.now()
	notAfter := now.Add(ttl)
	if notAfter.After(ca.cert.NotAfter) {
		notAfter = ca.cert.NotAfter // Never outlive the CA.
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: urn},
		URIs:                  []*url.URL{uri},
		NotBefore:             now.Add(-time.Minute), // Tolerate small clock skew.
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, csr.PublicKey, ca.key)
	if err != nil {
		return Issued{}, fmt.Errorf("pki: sign: %w", err)
	}
	return Issued{
		CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		Serial:         SerialString(serial),
		NotAfter:       notAfter,
	}, nil
}

// ParseCSR decodes a PEM CSR, checks its signature (proof that the requester
// holds the private key), and rejects weak keys.
func ParseCSR(csrPEM string) (*x509.CertificateRequest, error) {
	block, _ := pem.Decode([]byte(csrPEM))
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		return nil, ErrInvalidCSR
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, ErrInvalidCSR
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, ErrInvalidCSR
	}
	switch k := csr.PublicKey.(type) {
	case *ecdsa.PublicKey:
		if k.Curve != elliptic.P256() && k.Curve != elliptic.P384() {
			return nil, ErrWeakKey
		}
	case ed25519.PublicKey:
	case *rsa.PublicKey:
		if k.N.BitLen() < 2048 {
			return nil, ErrWeakKey
		}
	default:
		return nil, ErrWeakKey
	}
	return csr, nil
}

// ServerIDFromCertificate returns the server ID an Agent certificate is bound
// to (spec 7.2).
func ServerIDFromCertificate(cert *x509.Certificate) (uuid.UUID, error) {
	if len(cert.URIs) != 1 {
		return uuid.Nil, ErrNotAgentCert
	}
	raw := cert.URIs[0].String()
	if !strings.HasPrefix(raw, protocol.ServerURNPrefix) {
		return uuid.Nil, ErrNotAgentCert
	}
	id, err := uuid.Parse(strings.TrimPrefix(raw, protocol.ServerURNPrefix))
	if err != nil || cert.Subject.CommonName != raw {
		return uuid.Nil, ErrNotAgentCert
	}
	return id, nil
}

// SerialString formats a certificate serial as stored in agents.certificate_serial.
func SerialString(serial *big.Int) string {
	return strings.ToLower(serial.Text(16))
}

// LoadCertificate reads the first PEM certificate in path.
func LoadCertificate(path string) (*x509.Certificate, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("pki: read certificate: %w", err)
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("pki: %s does not contain a PEM certificate", path)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("pki: parse %s: %w", path, err)
	}
	return cert, nil
}

// Fingerprint returns the SHA-256 fingerprint of a DER certificate as
// lowercase hex. Agents pin the Agent Gateway's certificate by this value.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

func parsePrivateKey(keyPEM []byte) (crypto.Signer, error) {
	for {
		var block *pem.Block
		block, keyPEM = pem.Decode(keyPEM)
		if block == nil {
			return nil, errors.New("no PEM private key found")
		}
		var key any
		var err error
		switch block.Type {
		case "PRIVATE KEY":
			key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
		case "EC PRIVATE KEY":
			key, err = x509.ParseECPrivateKey(block.Bytes)
		case "RSA PRIVATE KEY":
			key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
		default:
			continue // For example "EC PARAMETERS" written by openssl.
		}
		if err != nil {
			return nil, err
		}
		signer, ok := key.(crypto.Signer)
		if !ok {
			return nil, errors.New("unsupported private key type")
		}
		return signer, nil
	}
}

func publicKeysEqual(a, b crypto.PublicKey) bool {
	type equaler interface{ Equal(crypto.PublicKey) bool }
	ea, ok := a.(equaler)
	return ok && ea.Equal(b)
}
