package agent

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// registrationTokenPrefix makes tokens recognizable, for example by secret
// scanners when one ends up in a log or a repository.
const registrationTokenPrefix = "usrt_"

// newRegistrationToken returns a one-time registration token and its SHA-256
// hash. Only the hash is stored (spec 7.2).
func newRegistrationToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = registrationTokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// validTokenFormat rejects obviously malformed tokens before a database
// lookup. The alphabet is also safe to embed in a shell command.
func validTokenFormat(token string) bool {
	rest, ok := strings.CutPrefix(token, registrationTokenPrefix)
	if !ok || len(rest) != 43 {
		return false
	}
	for _, r := range rest {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
