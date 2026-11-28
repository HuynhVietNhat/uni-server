package encryption

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newTestKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return key
}

func newTestKeyring(t *testing.T) *Keyring {
	t.Helper()
	k, err := NewKeyring(newTestKey(t))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	k := newTestKeyring(t)
	plaintext := []byte("postgres://app:s3cret@db:5432/app")
	aad := []byte("environment_variables:42:DATABASE_URL")

	ciphertext, version, err := k.Encrypt(plaintext, aad)
	if err != nil {
		t.Fatal(err)
	}
	if version != k.CurrentVersion() {
		t.Errorf("version = %q, want current %q", version, k.CurrentVersion())
	}
	if bytes.Contains(ciphertext, plaintext) {
		t.Fatal("ciphertext contains the plaintext")
	}

	got, err := k.Decrypt(ciphertext, version, aad)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Errorf("Decrypt = %q, want %q", got, plaintext)
	}
}

func TestEncryptUsesFreshNonces(t *testing.T) {
	k := newTestKeyring(t)
	a, _, err := k.Encrypt([]byte("same"), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := k.Encrypt([]byte("same"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a, b) {
		t.Fatal("encrypting the same plaintext twice produced identical ciphertexts")
	}
}

func TestDecryptRejectsWrongAAD(t *testing.T) {
	k := newTestKeyring(t)
	ciphertext, version, err := k.Encrypt([]byte("secret"), []byte("row:1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Decrypt(ciphertext, version, []byte("row:2")); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("err = %v, want ErrDecrypt", err)
	}
}

func TestDecryptRejectsTamperedCiphertext(t *testing.T) {
	k := newTestKeyring(t)
	ciphertext, version, err := k.Encrypt([]byte("secret"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext[len(ciphertext)-1] ^= 0xff
	if _, err := k.Decrypt(ciphertext, version, nil); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("err = %v, want ErrDecrypt", err)
	}
}

func TestDecryptRejectsUnknownVersion(t *testing.T) {
	k := newTestKeyring(t)
	ciphertext, _, err := k.Encrypt([]byte("secret"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Decrypt(ciphertext, "0000000000000000", nil); !errors.Is(err, ErrUnknownKeyVersion) {
		t.Fatalf("err = %v, want ErrUnknownKeyVersion", err)
	}
}

func TestDecryptRejectsMalformedInput(t *testing.T) {
	k := newTestKeyring(t)
	if _, err := k.Decrypt([]byte{1, 2, 3}, k.CurrentVersion(), nil); !errors.Is(err, ErrMalformed) {
		t.Fatalf("err = %v, want ErrMalformed", err)
	}
}

func TestRewrapMovesCiphertextToNewMasterKey(t *testing.T) {
	oldKey, newKey := newTestKey(t), newTestKey(t)

	oldRing, err := NewKeyring(oldKey)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, oldVersion, err := oldRing.Encrypt([]byte("secret"), []byte("row:1"))
	if err != nil {
		t.Fatal(err)
	}

	newRing, err := NewKeyring(newKey, oldKey)
	if err != nil {
		t.Fatal(err)
	}
	rewrapped, newVersion, err := newRing.Rewrap(ciphertext, oldVersion)
	if err != nil {
		t.Fatal(err)
	}
	if newVersion == oldVersion {
		t.Fatal("Rewrap kept the old key version")
	}

	got, err := newRing.Decrypt(rewrapped, newVersion, []byte("row:1"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "secret" {
		t.Errorf("Decrypt after Rewrap = %q, want %q", got, "secret")
	}

	// A keyring that only knows the old key can no longer read the data.
	if _, err := oldRing.Decrypt(rewrapped, newVersion, []byte("row:1")); !errors.Is(err, ErrUnknownKeyVersion) {
		t.Fatalf("err = %v, want ErrUnknownKeyVersion", err)
	}
}

func TestLoadKeyFile(t *testing.T) {
	dir := t.TempDir()

	key := newTestKey(t)
	valid := filepath.Join(dir, "master.key")
	if err := os.WriteFile(valid, []byte(base64.StdEncoding.EncodeToString(key)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadKeyFile(valid)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, key) {
		t.Error("LoadKeyFile returned a different key")
	}

	short := filepath.Join(dir, "short.key")
	if err := os.WriteFile(short, []byte(base64.StdEncoding.EncodeToString(key[:16])), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKeyFile(short); err == nil {
		t.Error("expected an error for a 16-byte key")
	}
}
