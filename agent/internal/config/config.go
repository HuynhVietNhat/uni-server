// Package config loads the Agent configuration (/etc/unified-agent/agent.yaml,
// spec 15.3).
package config

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultPath is the configuration file written by the install script.
const DefaultPath = "/etc/unified-agent/agent.yaml"

// Config is the Agent configuration.
type Config struct {
	// ControlPlaneURL is the Agent Gateway, e.g. https://deploy.example.com:8443.
	ControlPlaneURL string `yaml:"control_plane_url"`
	// GatewayFingerprint is the SHA-256 fingerprint of the Agent Gateway's
	// TLS certificate. The Agent pins it instead of trusting a public CA.
	GatewayFingerprint string `yaml:"gateway_fingerprint"`
	// StateDir holds the private key and certificate (default /var/lib/unified-agent).
	StateDir string `yaml:"state_dir"`
	// DockerSocket is the Docker Engine socket (default /var/run/docker.sock).
	DockerSocket string `yaml:"docker_socket"`
	// PolicyFile is the local deployment policy (default /etc/unified-agent/policy.yaml).
	PolicyFile string `yaml:"policy_file"`
}

// Load reads path, then applies environment overrides (UNIFIED_AGENT_URL,
// UNIFIED_AGENT_FINGERPRINT, UNIFIED_AGENT_STATE_DIR,
// UNIFIED_AGENT_DOCKER_SOCKET, UNIFIED_AGENT_POLICY_FILE). A missing file is allowed when the
// environment provides every required value, as in local development.
func Load(path string) (Config, error) {
	var cfg Config
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		dec.KnownFields(true)
		if err := dec.Decode(&cfg); err != nil {
			return Config{}, fmt.Errorf("config: parse %s: %w", path, err)
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return Config{}, fmt.Errorf("config: read %s: %w", path, err)
	}

	for env, field := range map[string]*string{
		"UNIFIED_AGENT_URL":           &cfg.ControlPlaneURL,
		"UNIFIED_AGENT_FINGERPRINT":   &cfg.GatewayFingerprint,
		"UNIFIED_AGENT_STATE_DIR":     &cfg.StateDir,
		"UNIFIED_AGENT_DOCKER_SOCKET": &cfg.DockerSocket,
		"UNIFIED_AGENT_POLICY_FILE":   &cfg.PolicyFile,
	} {
		if v := os.Getenv(env); v != "" {
			*field = v
		}
	}
	if cfg.StateDir == "" {
		cfg.StateDir = "/var/lib/unified-agent"
	}
	if cfg.DockerSocket == "" {
		cfg.DockerSocket = "/var/run/docker.sock"
	}
	if cfg.PolicyFile == "" {
		cfg.PolicyFile = "/etc/unified-agent/policy.yaml"
	}
	cfg.ControlPlaneURL = strings.TrimRight(cfg.ControlPlaneURL, "/")
	cfg.GatewayFingerprint = NormalizeFingerprint(cfg.GatewayFingerprint)

	var errs []error
	if u, err := url.Parse(cfg.ControlPlaneURL); err != nil || u.Scheme != "https" || u.Host == "" {
		errs = append(errs, fmt.Errorf("control_plane_url must be an https URL, got %q", cfg.ControlPlaneURL))
	}
	if b, err := hex.DecodeString(cfg.GatewayFingerprint); err != nil || len(b) != 32 {
		errs = append(errs, errors.New("gateway_fingerprint must be a SHA-256 fingerprint (64 hex digits)"))
	}
	return cfg, errors.Join(errs...)
}

// NormalizeFingerprint accepts "AB:CD:..." or "abcd..." and an optional
// "sha256:" prefix, and returns lowercase hex.
func NormalizeFingerprint(fp string) string {
	fp = strings.TrimSpace(strings.ToLower(fp))
	fp = strings.TrimPrefix(fp, "sha256:")
	fp = strings.TrimPrefix(fp, "sha256 fingerprint=")
	return strings.ReplaceAll(fp, ":", "")
}
