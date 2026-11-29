// Package config loads Control Plane settings from UNIFIED_* environment
// variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/your-org/unified-server/packages/protocol"
)

// Config holds Control Plane settings.
type Config struct {
	HTTPAddr      string
	DatabaseURL   string
	MasterKeyFile string
	SessionTTL    time.Duration
	SecureCookies bool

	// PublicURL is the dashboard's external URL. Install commands point to it.
	PublicURL string
	// Agent Gateway (spec 7.1): the dedicated mTLS listener for Agents.
	GatewayAddr       string
	GatewayCertFile   string
	GatewayKeyFile    string
	AgentCACertFile   string
	SignerSocket      string
	AgentOfflineAfter time.Duration

	// Agent installation (spec 15.3).
	AgentGatewayURL      string
	ReleasePublicKeyFile string
	AgentDistDir         string
}

// Load reads the configuration and reports every invalid or missing value at
// once.
//
//   - UNIFIED_HTTP_ADDR: listen address (default ":8080").
//   - UNIFIED_DATABASE_URL: PostgreSQL URL (required).
//   - UNIFIED_MASTER_KEY_FILE: path to the master encryption key (required).
//   - UNIFIED_SESSION_TTL: session lifetime, e.g. "12h" (default 12h).
//   - UNIFIED_SECURE_COOKIES: "false" only for local HTTP development (default true).
//   - UNIFIED_PUBLIC_URL: external dashboard URL, e.g. https://deploy.example.com (required).
//   - UNIFIED_GATEWAY_ADDR: Agent Gateway listen address (default ":8443").
//   - UNIFIED_GATEWAY_CERT_FILE, UNIFIED_GATEWAY_KEY_FILE: TLS certificate of the Agent Gateway (required).
//   - UNIFIED_AGENT_CA_CERT_FILE: Agent CA certificate, used to verify Agents (required). The CA key is never given to the API.
//   - UNIFIED_SIGNER_SOCKET: Certificate Signer socket (default /run/unified-signer/signer.sock).
//   - UNIFIED_AGENT_OFFLINE_AFTER: mark a server OFFLINE after this long without a heartbeat (default 90s, at least 60s).
//   - UNIFIED_AGENT_GATEWAY_URL: Agent Gateway URL that installed Agents connect to
//     (default https://<UNIFIED_PUBLIC_URL host>:<UNIFIED_GATEWAY_ADDR port>).
//   - UNIFIED_RELEASE_PUBLIC_KEY_FILE: Ed25519 public key that signs Agent binaries (required).
//     The private key belongs to the release pipeline and is never given to the Control Plane.
//   - UNIFIED_AGENT_DIST_DIR: directory with unified-agent-linux-{amd64,arm64} and their .sig files
//     (default /srv/unified-agent).
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:      envOr("UNIFIED_HTTP_ADDR", ":8080"),
		DatabaseURL:   os.Getenv("UNIFIED_DATABASE_URL"),
		MasterKeyFile: os.Getenv("UNIFIED_MASTER_KEY_FILE"),
		SessionTTL:    12 * time.Hour,
		SecureCookies: true,

		PublicURL:         strings.TrimRight(os.Getenv("UNIFIED_PUBLIC_URL"), "/"),
		GatewayAddr:       envOr("UNIFIED_GATEWAY_ADDR", ":8443"),
		GatewayCertFile:   os.Getenv("UNIFIED_GATEWAY_CERT_FILE"),
		GatewayKeyFile:    os.Getenv("UNIFIED_GATEWAY_KEY_FILE"),
		AgentCACertFile:   os.Getenv("UNIFIED_AGENT_CA_CERT_FILE"),
		SignerSocket:      envOr("UNIFIED_SIGNER_SOCKET", "/run/unified-signer/signer.sock"),
		AgentOfflineAfter: 90 * time.Second,

		AgentGatewayURL:      strings.TrimRight(os.Getenv("UNIFIED_AGENT_GATEWAY_URL"), "/"),
		ReleasePublicKeyFile: os.Getenv("UNIFIED_RELEASE_PUBLIC_KEY_FILE"),
		AgentDistDir:         envOr("UNIFIED_AGENT_DIST_DIR", "/srv/unified-agent"),
	}

	var errs []error
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("UNIFIED_DATABASE_URL is required"))
	}
	if cfg.MasterKeyFile == "" {
		errs = append(errs, errors.New("UNIFIED_MASTER_KEY_FILE is required"))
	}
	for name, value := range map[string]string{
		"UNIFIED_GATEWAY_CERT_FILE":       cfg.GatewayCertFile,
		"UNIFIED_GATEWAY_KEY_FILE":        cfg.GatewayKeyFile,
		"UNIFIED_AGENT_CA_CERT_FILE":      cfg.AgentCACertFile,
		"UNIFIED_RELEASE_PUBLIC_KEY_FILE": cfg.ReleasePublicKeyFile,
	} {
		if value == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	if u, err := url.Parse(cfg.PublicURL); cfg.PublicURL == "" || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		errs = append(errs, fmt.Errorf("UNIFIED_PUBLIC_URL must be an http(s) URL such as https://deploy.example.com, got %q", cfg.PublicURL))
	}
	if cfg.AgentGatewayURL == "" {
		cfg.AgentGatewayURL = defaultGatewayURL(cfg.PublicURL, cfg.GatewayAddr)
	}
	if u, err := url.Parse(cfg.AgentGatewayURL); err != nil || u.Scheme != "https" || u.Host == "" {
		errs = append(errs, fmt.Errorf("UNIFIED_AGENT_GATEWAY_URL must be an https URL such as https://deploy.example.com:8443, got %q", cfg.AgentGatewayURL))
	}
	if v := os.Getenv("UNIFIED_AGENT_OFFLINE_AFTER"); v != "" {
		d, err := time.ParseDuration(v)
		// Shorter than two heartbeats would flag healthy Agents as offline.
		if minimum := 2 * protocol.HeartbeatInterval; err != nil || d < minimum {
			errs = append(errs, fmt.Errorf("UNIFIED_AGENT_OFFLINE_AFTER must be a duration of at least %s (two heartbeats), got %q", minimum, v))
		} else {
			cfg.AgentOfflineAfter = d
		}
	}
	if v := os.Getenv("UNIFIED_SESSION_TTL"); v != "" {
		ttl, err := time.ParseDuration(v)
		if err != nil || ttl <= 0 {
			errs = append(errs, fmt.Errorf("UNIFIED_SESSION_TTL must be a positive duration such as 12h, got %q", v))
		} else {
			cfg.SessionTTL = ttl
		}
	}
	if v := os.Getenv("UNIFIED_SECURE_COOKIES"); v != "" {
		secure, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("UNIFIED_SECURE_COOKIES must be true or false, got %q", v))
		} else {
			cfg.SecureCookies = secure
		}
	}
	return cfg, errors.Join(errs...)
}

// defaultGatewayURL derives the Agent Gateway URL from the public URL's host
// and the gateway's listen port.
func defaultGatewayURL(publicURL, gatewayAddr string) string {
	u, err := url.Parse(publicURL)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	_, port, err := net.SplitHostPort(gatewayAddr)
	if err != nil || port == "" {
		port = "8443"
	}
	return "https://" + net.JoinHostPort(u.Hostname(), port)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
