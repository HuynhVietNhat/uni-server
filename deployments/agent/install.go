// Package agentinstall renders the Agent install script and holds the files
// it installs: the systemd unit and the default local policy (spec 15.3).
package agentinstall

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"embed"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"text/template"
)

//go:embed install.sh.tmpl unified-agent.service policy.yaml
var files embed.FS

// Params are the values the Control Plane fills in.
type Params struct {
	// ControlPlaneURL serves the script and the binaries (the dashboard URL).
	ControlPlaneURL string
	// GatewayURL is the Agent Gateway the installed Agent connects to.
	GatewayURL string
	// GatewayFingerprint is the SHA-256 of the gateway's certificate, pinned by the Agent.
	GatewayFingerprint string
	// ReleasePublicKeyPEM is the Ed25519 key that signs Agent binaries.
	ReleasePublicKeyPEM []byte
}

// Every value is inserted into a shell script, so each one must match a
// strict pattern without quotes, spaces, or shell metacharacters.
var (
	urlPattern         = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~/-]*)?$`)
	fingerprintPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Script is a rendered install script.
type Script struct {
	Body                  []byte
	ReleaseKeyFingerprint string
	ReleaseKey            ed25519.PublicKey
}

// Render validates p and renders the install script.
func Render(p Params) (Script, error) {
	controlPlane := strings.TrimRight(p.ControlPlaneURL, "/")
	gateway := strings.TrimRight(p.GatewayURL, "/")
	var errs []error
	if !urlPattern.MatchString(controlPlane) {
		errs = append(errs, fmt.Errorf("control plane URL %q is not a plain http(s) URL", controlPlane))
	}
	if !urlPattern.MatchString(gateway) || !strings.HasPrefix(gateway, "https://") {
		errs = append(errs, fmt.Errorf("gateway URL %q is not a plain https URL", gateway))
	}
	if !fingerprintPattern.MatchString(p.GatewayFingerprint) {
		errs = append(errs, errors.New("gateway fingerprint must be 64 lowercase hex digits"))
	}
	key, keyPEM, err := ParseReleaseKey(p.ReleasePublicKeyPEM)
	if err != nil {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return Script{}, fmt.Errorf("agentinstall: %w", err)
	}

	unit, err := files.ReadFile("unified-agent.service")
	if err != nil {
		return Script{}, err
	}
	policy, err := files.ReadFile("policy.yaml")
	if err != nil {
		return Script{}, err
	}
	tmpl, err := template.New("install.sh.tmpl").Delims("[[", "]]").Option("missingkey=error").ParseFS(files, "install.sh.tmpl")
	if err != nil {
		return Script{}, err
	}
	fingerprint := releaseFingerprint(key)
	var out bytes.Buffer
	if err := tmpl.Execute(&out, map[string]string{
		"ControlPlaneURL":       controlPlane,
		"GatewayURL":            gateway,
		"GatewayFingerprint":    p.GatewayFingerprint,
		"ReleaseKeyFingerprint": fingerprint,
		"ReleasePublicKey":      strings.TrimSpace(string(keyPEM)),
		"Unit":                  strings.TrimSpace(string(unit)),
		"Policy":                strings.TrimSpace(string(policy)),
	}); err != nil {
		return Script{}, err
	}
	return Script{Body: out.Bytes(), ReleaseKeyFingerprint: fingerprint, ReleaseKey: key}, nil
}

// ParseReleaseKey decodes a PEM Ed25519 public key and returns it with a
// canonical re-encoding, so the script only ever contains base64 text.
func ParseReleaseKey(raw []byte) (ed25519.PublicKey, []byte, error) {
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, nil, errors.New("release public key must be a PEM \"PUBLIC KEY\"")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("release public key: %w", err)
	}
	key, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, nil, errors.New("release public key must be an Ed25519 key")
	}
	der, _ := x509.MarshalPKIXPublicKey(key)
	return key, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

func releaseFingerprint(key ed25519.PublicKey) string {
	der, _ := x509.MarshalPKIXPublicKey(key)
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}
