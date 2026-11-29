package pki

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

func newTestCA(t *testing.T) *CA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := NewCA(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	return ca
}

func newCSR(t *testing.T, tmpl *x509.CertificateRequest) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, tmpl, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func parseIssued(t *testing.T, issued Issued) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode([]byte(issued.CertificatePEM))
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func TestSignAgentCSRBindsServerAndIgnoresRequestedSubject(t *testing.T) {
	ca := newTestCA(t)
	serverID := uuid.New()
	// The CSR asks for another identity and for a CA certificate; both are ignored.
	csr := newCSR(t, &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: "urn:unified-server:server:" + uuid.NewString()},
		DNSNames: []string{"evil.example.com"},
	})

	issued, err := ca.SignAgentCSR(csr, serverID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cert := parseIssued(t, issued)

	got, err := ServerIDFromCertificate(cert)
	if err != nil || got != serverID {
		t.Fatalf("ServerIDFromCertificate = %v, %v; want %v", got, err, serverID)
	}
	if cert.IsCA || len(cert.DNSNames) != 0 {
		t.Error("issued certificate is a CA or carries requested DNS names")
	}
	if len(cert.ExtKeyUsage) != 1 || cert.ExtKeyUsage[0] != x509.ExtKeyUsageClientAuth {
		t.Errorf("ExtKeyUsage = %v, want client auth only", cert.ExtKeyUsage)
	}
	if issued.Serial != SerialString(cert.SerialNumber) {
		t.Errorf("serial = %s, certificate has %s", issued.Serial, SerialString(cert.SerialNumber))
	}

	pool := x509.NewCertPool()
	pool.AddCert(ca.cert)
	if _, err := cert.Verify(x509.VerifyOptions{Roots: pool, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		t.Errorf("issued certificate does not verify against the CA: %v", err)
	}
}

func TestSignAgentCSRNeverOutlivesCA(t *testing.T) {
	ca := newTestCA(t)
	issued, err := ca.SignAgentCSR(newCSR(t, &x509.CertificateRequest{}), uuid.New(), 10*365*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if issued.NotAfter.After(ca.cert.NotAfter) {
		t.Errorf("NotAfter %v is after the CA's %v", issued.NotAfter, ca.cert.NotAfter)
	}
}

func TestParseCSRRejectsInvalidInput(t *testing.T) {
	if _, err := ParseCSR("not a csr"); !errors.Is(err, ErrInvalidCSR) {
		t.Errorf("garbage: err = %v, want ErrInvalidCSR", err)
	}

	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, weak)
	if err != nil {
		t.Fatal(err)
	}
	weakPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
	if _, err := ParseCSR(weakPEM); !errors.Is(err, ErrWeakKey) {
		t.Errorf("RSA-1024: err = %v, want ErrWeakKey", err)
	}

	// Tamper with the signed content so the signature no longer verifies.
	block, _ := pem.Decode([]byte(newCSR(t, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "aaaa"}})))
	for i := range block.Bytes {
		if string(block.Bytes[i:i+4]) == "aaaa" {
			block.Bytes[i] = 'b'
			break
		}
	}
	if _, err := ParseCSR(string(pem.EncodeToMemory(block))); !errors.Is(err, ErrInvalidCSR) {
		t.Errorf("tampered CSR: err = %v, want ErrInvalidCSR", err)
	}
}

func TestServerIDFromCertificateRejectsOtherCertificates(t *testing.T) {
	if _, err := ServerIDFromCertificate(&x509.Certificate{Subject: pkix.Name{CommonName: "web"}}); !errors.Is(err, ErrNotAgentCert) {
		t.Errorf("err = %v, want ErrNotAgentCert", err)
	}
}

func TestSignerOverUnixSocket(t *testing.T) {
	ca := newTestCA(t)
	socket := filepath.Join(t.TempDir(), "signer.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := &http.Server{Handler: SignerHandler(ca, time.Hour, rate.NewLimiter(0, 1), logger)}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	client := NewClient(socket)
	ctx := context.Background()
	serverID := uuid.New()
	resp, err := client.Sign(ctx, SignRequest{ServerID: serverID.String(), CSR: newCSR(t, &x509.CertificateRequest{}), Reason: "register"})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := ServerIDFromCertificate(parseIssued(t, Issued{CertificatePEM: resp.CertificatePEM})); got != serverID {
		t.Errorf("server ID = %v, want %v", got, serverID)
	}

	// The limiter allows a burst of one and never refills.
	_, err = client.Sign(ctx, SignRequest{ServerID: serverID.String(), CSR: newCSR(t, &x509.CertificateRequest{}), Reason: "renew"})
	if !errors.Is(err, ErrRateLimited) {
		t.Errorf("second request: err = %v, want ErrRateLimited", err)
	}
}
