// Package release signs and verifies Agent binaries with Ed25519 (spec 12.4).
//
// The private key belongs to the release pipeline, never to the Control
// Plane. Signatures are raw 64-byte Ed25519 signatures over the binary, the
// format `openssl pkeyutl -verify -rawin` checks in the install script.
package release

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
)

// GenerateKey returns a new key pair as PEM: PKCS#8 private key and SPKI
// public key.
func GenerateKey() (privatePEM, publicPEM []byte, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}),
		pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}), nil
}

// ParsePrivateKey decodes a PEM PKCS#8 Ed25519 private key.
func ParsePrivateKey(privatePEM []byte) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(privatePEM)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New("release: not a PEM private key")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("release: %w", err)
	}
	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("release: not an Ed25519 key")
	}
	return priv, nil
}

// ParsePublicKey decodes a PEM SPKI Ed25519 public key.
func ParsePublicKey(publicPEM []byte) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(publicPEM)
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, errors.New("release: not a PEM public key")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("release: %w", err)
	}
	pub, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("release: not an Ed25519 key")
	}
	return pub, nil
}

// Fingerprint is the SHA-256 of the DER public key, as lowercase hex. The
// documentation publishes it so administrators can check the install script.
func Fingerprint(pub ed25519.PublicKey) string {
	der, _ := x509.MarshalPKIXPublicKey(pub)
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// Sign signs a binary.
func Sign(priv ed25519.PrivateKey, binary []byte) []byte {
	return ed25519.Sign(priv, binary)
}

// Verify reports whether sig is a valid signature of binary.
func Verify(pub ed25519.PublicKey, binary, sig []byte) bool {
	return len(sig) == ed25519.SignatureSize && ed25519.Verify(pub, binary, sig)
}
