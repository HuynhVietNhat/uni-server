package agentinstall

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func releaseKeyPEM(t *testing.T) []byte {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(pub)
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func validParams(t *testing.T) Params {
	return Params{
		ControlPlaneURL:     "https://deploy.example.com/",
		GatewayURL:          "https://deploy.example.com:8443",
		GatewayFingerprint:  strings.Repeat("ab", 32),
		ReleasePublicKeyPEM: releaseKeyPEM(t),
	}
}

func TestRenderFillsInEveryValue(t *testing.T) {
	script, err := Render(validParams(t))
	if err != nil {
		t.Fatal(err)
	}
	body := string(script.Body)
	for _, want := range []string{
		"CONTROL_PLANE_URL='https://deploy.example.com'",
		"GATEWAY_URL='https://deploy.example.com:8443'",
		"GATEWAY_FINGERPRINT='" + strings.Repeat("ab", 32) + "'",
		"RELEASE_KEY_FINGERPRINT='" + script.ReleaseKeyFingerprint + "'",
		"-----BEGIN PUBLIC KEY-----",
		"ExecStart=/usr/local/bin/unified-agent run",
		"allow_privileged: false",
		"{{.Server.Version}}", // Docker's template survives the [[ ]] delimiters.
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered script does not contain %q", want)
		}
	}
	if strings.Contains(body, "[[") {
		t.Error("rendered script still contains a template action")
	}
}

func TestRenderedScriptIsValidPOSIXShell(t *testing.T) {
	script, err := Render(validParams(t))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "install.sh")
	if err := os.WriteFile(path, script.Body, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, shell := range []string{"sh", "dash"} {
		if _, err := exec.LookPath(shell); err != nil {
			continue
		}
		if out, err := exec.Command(shell, "-n", path).CombinedOutput(); err != nil {
			t.Errorf("%s -n: %v\n%s", shell, err, out)
		}
	}
}

func TestRenderRejectsShellInjection(t *testing.T) {
	for name, mutate := range map[string]func(*Params){
		"quote in URL":         func(p *Params) { p.ControlPlaneURL = "https://x.example.com/'; rm -rf / #" },
		"command substitution": func(p *Params) { p.ControlPlaneURL = "https://$(id).example.com" },
		"http gateway":         func(p *Params) { p.GatewayURL = "http://deploy.example.com:8443" },
		"bad fingerprint":      func(p *Params) { p.GatewayFingerprint = "ab'cd" },
		"non-Ed25519 key": func(p *Params) {
			p.ReleasePublicKeyPEM = []byte("-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n")
		},
	} {
		p := validParams(t)
		mutate(&p)
		if _, err := Render(p); err == nil {
			t.Errorf("%s: Render accepted invalid input", name)
		}
	}
}
