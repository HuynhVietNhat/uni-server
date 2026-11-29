package security

import (
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// selfSign issues a certificate for the CSR's key, standing in for the CA.
func selfSign(t *testing.T, keyPEM []byte) string {
	t.Helper()
	block, _ := pem.Decode(keyPEM)
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(2 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, publicKey(key), key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestStoreSaveAndLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); !errors.Is(err, ErrNotRegistered) {
		t.Fatalf("Load before registration: err = %v, want ErrNotRegistered", err)
	}

	keyPEM, csrPEM, err := NewKeyAndCSR()
	if err != nil || csrPEM == "" {
		t.Fatal(err)
	}
	if err := store.Save(keyPEM, selfSign(t, keyPEM)); err != nil {
		t.Fatal(err)
	}
	cert, err := store.Load()
	if err != nil || cert.Leaf == nil {
		t.Fatalf("Load = %v", err)
	}

	info, err := os.Stat(filepath.Join(dir, keyFile))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("key file mode = %v, want 0600", info.Mode().Perm())
	}
	if dirInfo, _ := os.Stat(dir); dirInfo.Mode().Perm() != 0o700 {
		t.Errorf("state directory mode = %v, want 0700", dirInfo.Mode().Perm())
	}
}

func TestStoreRejectsMismatchedPair(t *testing.T) {
	store, _ := NewStore(t.TempDir())
	keyA, _, _ := NewKeyAndCSR()
	keyB, _, _ := NewKeyAndCSR()
	if err := store.Save(keyA, selfSign(t, keyB)); err == nil {
		t.Error("a certificate for another key was saved")
	}
}

func TestRenewAt(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	leaf := &x509.Certificate{NotBefore: start, NotAfter: start.Add(30 * 24 * time.Hour)}
	if got, want := RenewAt(leaf), start.Add(20*24*time.Hour); !got.Equal(want) {
		t.Errorf("RenewAt = %v, want %v", got, want)
	}
}

func TestPinnedTLSConfigRejectsInvalidFingerprint(t *testing.T) {
	if _, err := PinnedTLSConfig("abc", nil); err == nil {
		t.Error("an invalid fingerprint was accepted")
	}
}
