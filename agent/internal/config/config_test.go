package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fp = "aa11bb22cc33dd44ee55ff6600112233445566778899aabbccddeeff00112233"

func TestLoadFileAndEnvOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.yaml")
	content := "control_plane_url: https://cp.example.com:8443/\ngateway_fingerprint: \"" + strings.ToUpper(fp) + "\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UNIFIED_AGENT_STATE_DIR", "/tmp/state")

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ControlPlaneURL != "https://cp.example.com:8443" || cfg.GatewayFingerprint != fp {
		t.Errorf("cfg = %+v", cfg)
	}
	if cfg.StateDir != "/tmp/state" || cfg.DockerSocket != "/var/run/docker.sock" {
		t.Errorf("state dir or docker socket not applied: %+v", cfg)
	}
}

func TestLoadRejectsInsecureOrMissingValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.yaml")
	if err := os.WriteFile(path, []byte("control_plane_url: http://cp.example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "https") || !strings.Contains(err.Error(), "fingerprint") {
		t.Errorf("err = %v, want errors for the URL and the fingerprint", err)
	}
}

func TestLoadRejectsUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.yaml")
	if err := os.WriteFile(path, []byte("control_plane_url: https://x\nshell: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("an unknown key was accepted")
	}
}

func TestNormalizeFingerprint(t *testing.T) {
	if got := NormalizeFingerprint(" SHA256:AA:11 "); got != "aa11" {
		t.Errorf("NormalizeFingerprint = %q", got)
	}
}
