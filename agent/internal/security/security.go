// Package security handles the Agent's key and certificate storage and the
// TLS configuration that pins the Agent Gateway's certificate.
package security

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	keyFile  = "agent.key"
	certFile = "agent.crt"
)

// ErrNotRegistered means the state directory has no certificate yet.
var ErrNotRegistered = errors.New("security: the Agent is not registered; run `unified-agent register` first")

// Store keeps the private key and certificate in the state directory
// (spec 12.4: directory 0700, private key 0600).
type Store struct {
	dir string
}

// NewStore returns a Store for dir, creating it with mode 0700 if needed.
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("security: create state directory: %w", err)
	}
	return &Store{dir: dir}, nil
}

// NewKeyAndCSR generates a new P-256 private key and a CSR for it. The key
// never leaves the VPS; the Control Plane sets the certificate subject, so
// the CSR carries none.
func NewKeyAndCSR() (keyPEM []byte, csrPEM string, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return nil, "", err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, "", err
	}
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	csrPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
	return keyPEM, csrPEM, nil
}

// Save stores a key and its certificate after checking that they match.
// Both are written to temporary files first and then renamed, so a crash
// never leaves a half-written file.
func (s *Store) Save(keyPEM []byte, certPEM string) error {
	if _, err := tls.X509KeyPair([]byte(certPEM), keyPEM); err != nil {
		return fmt.Errorf("security: certificate does not match the key: %w", err)
	}
	if err := writeAtomic(filepath.Join(s.dir, keyFile), keyPEM, 0o600); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.dir, certFile), []byte(certPEM), 0o644)
}

// Load returns the stored key pair with its parsed leaf certificate.
func (s *Store) Load() (tls.Certificate, error) {
	cert, err := tls.LoadX509KeyPair(filepath.Join(s.dir, certFile), filepath.Join(s.dir, keyFile))
	if errors.Is(err, os.ErrNotExist) {
		return tls.Certificate{}, ErrNotRegistered
	}
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("security: load certificate: %w", err)
	}
	if cert.Leaf == nil {
		if cert.Leaf, err = x509.ParseCertificate(cert.Certificate[0]); err != nil {
			return tls.Certificate{}, err
		}
	}
	return cert, nil
}

// RenewAt returns when a certificate should be renewed: after two thirds of
// its lifetime (spec 7.2).
func RenewAt(leaf *x509.Certificate) time.Time {
	lifetime := leaf.NotAfter.Sub(leaf.NotBefore)
	return leaf.NotBefore.Add(lifetime * 2 / 3)
}

// PinnedTLSConfig trusts exactly the Agent Gateway certificate whose SHA-256
// fingerprint is pinned, and presents client if it is not nil.
func PinnedTLSConfig(fingerprint string, client *tls.Certificate) (*tls.Config, error) {
	want, err := hex.DecodeString(fingerprint)
	if err != nil || len(want) != sha256.Size {
		return nil, errors.New("security: invalid gateway fingerprint")
	}
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS13,
		// Standard verification is replaced by the pin below: the gateway
		// certificate is not issued by a public CA.
		InsecureSkipVerify: true, //nolint:gosec // VerifyConnection pins the certificate.
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("security: the gateway sent no certificate")
			}
			got := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(got[:], want) != 1 {
				return fmt.Errorf("security: gateway certificate fingerprint %x does not match the pinned fingerprint", got)
			}
			return nil
		},
	}
	if client != nil {
		cfg.Certificates = []tls.Certificate{*client}
	}
	return cfg, nil
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("security: create temporary file: %w", err)
	}
	defer os.Remove(tmp.Name()) // No-op after a successful rename.
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
