package encryption

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Ciphertext layout (format 1):
//
//	[1 byte format][12-byte wrap nonce][48-byte wrapped data key][12-byte data nonce][payload + 16-byte tag]
//
// Each ciphertext has its own random AES-256 data key. The data key is
// wrapped with a master key (AES-256-GCM); the key version stored next to
// the ciphertext selects which master key.
const (
	keySize        = 32
	nonceSize      = 12
	tagSize        = 16
	wrappedSize    = keySize + tagSize
	formatV1       = byte(1)
	wrapNonceStart = 1
	wrappedStart   = wrapNonceStart + nonceSize
	dataNonceStart = wrappedStart + wrappedSize
	headerSize     = dataNonceStart + nonceSize
)

var (
	ErrUnknownKeyVersion = errors.New("encryption: unknown key version")
	ErrMalformed         = errors.New("encryption: malformed ciphertext")
	ErrDecrypt           = errors.New("encryption: decryption failed")
)

// Keyring holds the master keys. The current key encrypts new data; previous
// keys only decrypt and rewrap existing data during rotation.
type Keyring struct {
	current string
	keys    map[string]cipher.AEAD
}

// LoadKeyFile reads a base64-encoded 32-byte master key, as produced by
// `openssl rand -base64 32`.
func LoadKeyFile(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("encryption: read key file: %w", err)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, fmt.Errorf("encryption: decode key file %s: %w", path, err)
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("encryption: key file %s must contain %d bytes, got %d", path, keySize, len(key))
	}
	return key, nil
}

// NewKeyring creates a keyring that encrypts with current. Previous keys stay
// available for decryption and rewrapping.
func NewKeyring(current []byte, previous ...[]byte) (*Keyring, error) {
	k := &Keyring{keys: make(map[string]cipher.AEAD, 1+len(previous))}
	version, err := k.add(current)
	if err != nil {
		return nil, err
	}
	k.current = version
	for _, key := range previous {
		if _, err := k.add(key); err != nil {
			return nil, err
		}
	}
	return k, nil
}

// KeyVersion identifies a master key without revealing it. It is stored next
// to each ciphertext (the key_version columns).
func KeyVersion(key []byte) string {
	h := sha256.New()
	h.Write([]byte("unified-server/master-key-version/v1"))
	h.Write(key)
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// CurrentVersion returns the version of the key used for new encryptions.
func (k *Keyring) CurrentVersion() string {
	return k.current
}

// Encrypt encrypts plaintext with a fresh data key and wraps the data key
// with the current master key. aad binds the ciphertext to its context, for
// example "environment_variables:<id>:<key>", so that it cannot be moved to
// another row. It returns the ciphertext and the master key version.
func (k *Keyring) Encrypt(plaintext, aad []byte) ([]byte, string, error) {
	dek := make([]byte, keySize)
	if _, err := rand.Read(dek); err != nil {
		return nil, "", fmt.Errorf("encryption: generate data key: %w", err)
	}
	defer clear(dek)

	dataAEAD, err := newAEAD(dek)
	if err != nil {
		return nil, "", err
	}

	out := make([]byte, headerSize, headerSize+len(plaintext)+tagSize)
	out[0] = formatV1
	if _, err := rand.Read(out[wrapNonceStart:wrappedStart]); err != nil {
		return nil, "", fmt.Errorf("encryption: generate nonce: %w", err)
	}
	if _, err := rand.Read(out[dataNonceStart:headerSize]); err != nil {
		return nil, "", fmt.Errorf("encryption: generate nonce: %w", err)
	}

	wrapped := k.keys[k.current].Seal(nil, out[wrapNonceStart:wrappedStart], dek, []byte(k.current))
	copy(out[wrappedStart:dataNonceStart], wrapped)

	return dataAEAD.Seal(out, out[dataNonceStart:headerSize], plaintext, aad), k.current, nil
}

// Decrypt reverses Encrypt. version and aad must match the values used when
// encrypting.
func (k *Keyring) Decrypt(ciphertext []byte, version string, aad []byte) ([]byte, error) {
	dek, err := k.unwrap(ciphertext, version)
	if err != nil {
		return nil, err
	}
	defer clear(dek)

	dataAEAD, err := newAEAD(dek)
	if err != nil {
		return nil, err
	}
	plaintext, err := dataAEAD.Open(nil, ciphertext[dataNonceStart:headerSize], ciphertext[headerSize:], aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plaintext, nil
}

// Rewrap re-encrypts only the data key with the current master key. The
// payload is never decrypted, so master key rotation is cheap (spec 12.10).
func (k *Keyring) Rewrap(ciphertext []byte, version string) ([]byte, string, error) {
	if version == k.current {
		return ciphertext, version, nil
	}
	dek, err := k.unwrap(ciphertext, version)
	if err != nil {
		return nil, "", err
	}
	defer clear(dek)

	out := make([]byte, len(ciphertext))
	copy(out, ciphertext)
	if _, err := rand.Read(out[wrapNonceStart:wrappedStart]); err != nil {
		return nil, "", fmt.Errorf("encryption: generate nonce: %w", err)
	}
	wrapped := k.keys[k.current].Seal(nil, out[wrapNonceStart:wrappedStart], dek, []byte(k.current))
	copy(out[wrappedStart:dataNonceStart], wrapped)
	return out, k.current, nil
}

func (k *Keyring) add(key []byte) (string, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return "", err
	}
	version := KeyVersion(key)
	k.keys[version] = aead
	return version, nil
}

func (k *Keyring) unwrap(ciphertext []byte, version string) ([]byte, error) {
	if len(ciphertext) < headerSize+tagSize || ciphertext[0] != formatV1 {
		return nil, ErrMalformed
	}
	kek, ok := k.keys[version]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownKeyVersion, version)
	}
	dek, err := kek.Open(nil, ciphertext[wrapNonceStart:wrappedStart], ciphertext[wrappedStart:dataNonceStart], []byte(version))
	if err != nil {
		return nil, ErrDecrypt
	}
	return dek, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("encryption: key must be %d bytes, got %d", keySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("encryption: %w", err)
	}
	return cipher.NewGCM(block)
}
