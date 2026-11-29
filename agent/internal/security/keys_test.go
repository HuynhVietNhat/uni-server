package security

import (
	"crypto"
	"crypto/ecdsa"
)

func publicKey(key any) crypto.PublicKey {
	return key.(*ecdsa.PrivateKey).Public()
}
