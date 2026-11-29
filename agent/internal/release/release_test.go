package release

import "testing"

func TestSignAndVerify(t *testing.T) {
	privPEM, pubPEM, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	priv, err := ParsePrivateKey(privPEM)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ParsePublicKey(pubPEM)
	if err != nil {
		t.Fatal(err)
	}
	binary := []byte("\x7fELF pretend agent")
	sig := Sign(priv, binary)
	if !Verify(pub, binary, sig) {
		t.Fatal("a valid signature did not verify")
	}
	if Verify(pub, append(binary, 'x'), sig) {
		t.Error("a signature verified for a modified binary")
	}
	_, otherPEM, _ := GenerateKey()
	other, _ := ParsePublicKey(otherPEM)
	if Verify(other, binary, sig) {
		t.Error("a signature verified with another key")
	}
	if len(Fingerprint(pub)) != 64 {
		t.Errorf("Fingerprint = %q, want 64 hex digits", Fingerprint(pub))
	}
}

func TestParseRejectsWrongBlocks(t *testing.T) {
	privPEM, pubPEM, _ := GenerateKey()
	if _, err := ParsePublicKey(privPEM); err == nil {
		t.Error("a private key parsed as a public key")
	}
	if _, err := ParsePrivateKey(pubPEM); err == nil {
		t.Error("a public key parsed as a private key")
	}
}
