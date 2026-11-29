package config

import (
	"strings"
	"testing"
	"time"
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("UNIFIED_DATABASE_URL", "postgres://localhost/unified")
	t.Setenv("UNIFIED_MASTER_KEY_FILE", "/run/secrets/master_key")
	t.Setenv("UNIFIED_PUBLIC_URL", "http://localhost:3000/")
	t.Setenv("UNIFIED_GATEWAY_CERT_FILE", "/run/secrets/gateway_cert")
	t.Setenv("UNIFIED_GATEWAY_KEY_FILE", "/run/secrets/gateway_key")
	t.Setenv("UNIFIED_AGENT_CA_CERT_FILE", "/run/secrets/agent_ca_cert")
	t.Setenv("UNIFIED_RELEASE_PUBLIC_KEY_FILE", "/run/secrets/release_public_key")
}

func TestLoadReportsAllMissingValues(t *testing.T) {
	t.Setenv("UNIFIED_DATABASE_URL", "")
	t.Setenv("UNIFIED_MASTER_KEY_FILE", "")
	t.Setenv("UNIFIED_PUBLIC_URL", "")
	t.Setenv("UNIFIED_GATEWAY_CERT_FILE", "")
	t.Setenv("UNIFIED_GATEWAY_KEY_FILE", "")
	t.Setenv("UNIFIED_AGENT_CA_CERT_FILE", "")
	t.Setenv("UNIFIED_RELEASE_PUBLIC_KEY_FILE", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected an error for missing configuration")
	}
	for _, name := range []string{"UNIFIED_DATABASE_URL", "UNIFIED_MASTER_KEY_FILE", "UNIFIED_PUBLIC_URL",
		"UNIFIED_GATEWAY_CERT_FILE", "UNIFIED_GATEWAY_KEY_FILE", "UNIFIED_AGENT_CA_CERT_FILE", "UNIFIED_RELEASE_PUBLIC_KEY_FILE"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	setRequired(t)
	t.Setenv("UNIFIED_HTTP_ADDR", "")
	t.Setenv("UNIFIED_SESSION_TTL", "")
	t.Setenv("UNIFIED_SECURE_COOKIES", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, ":8080")
	}
	if cfg.SessionTTL != 12*time.Hour {
		t.Errorf("SessionTTL = %v, want 12h", cfg.SessionTTL)
	}
	if !cfg.SecureCookies {
		t.Error("SecureCookies = false, want true by default")
	}
	if cfg.PublicURL != "http://localhost:3000" {
		t.Errorf("PublicURL = %q, want the trailing slash removed", cfg.PublicURL)
	}
	if cfg.GatewayAddr != ":8443" || cfg.AgentOfflineAfter != 90*time.Second {
		t.Errorf("GatewayAddr = %q, AgentOfflineAfter = %v; want :8443 and 90s", cfg.GatewayAddr, cfg.AgentOfflineAfter)
	}
}

func TestLoadRejectsInvalidPublicURL(t *testing.T) {
	setRequired(t)
	for _, v := range []string{"localhost:3000", "ftp://example.com", "https://"} {
		t.Setenv("UNIFIED_PUBLIC_URL", v)
		if _, err := Load(); err == nil {
			t.Errorf("UNIFIED_PUBLIC_URL=%q was accepted", v)
		}
	}
}

func TestLoadParsesSessionSettings(t *testing.T) {
	setRequired(t)
	t.Setenv("UNIFIED_SESSION_TTL", "30m")
	t.Setenv("UNIFIED_SECURE_COOKIES", "false")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SessionTTL != 30*time.Minute {
		t.Errorf("SessionTTL = %v, want 30m", cfg.SessionTTL)
	}
	if cfg.SecureCookies {
		t.Error("SecureCookies = true, want false")
	}
}

func TestLoadRejectsInvalidSessionSettings(t *testing.T) {
	setRequired(t)
	t.Setenv("UNIFIED_SESSION_TTL", "-5m")
	t.Setenv("UNIFIED_SECURE_COOKIES", "maybe")

	_, err := Load()
	if err == nil {
		t.Fatal("expected an error for invalid session settings")
	}
	for _, name := range []string{"UNIFIED_SESSION_TTL", "UNIFIED_SECURE_COOKIES"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}

func TestLoadRejectsOfflineAfterShorterThanTwoHeartbeats(t *testing.T) {
	setRequired(t)
	t.Setenv("UNIFIED_AGENT_OFFLINE_AFTER", "20s")
	if _, err := Load(); err == nil {
		t.Error("UNIFIED_AGENT_OFFLINE_AFTER=20s was accepted although heartbeats come every 30s")
	}
	t.Setenv("UNIFIED_AGENT_OFFLINE_AFTER", "60s")
	if cfg, err := Load(); err != nil || cfg.AgentOfflineAfter != 60*time.Second {
		t.Errorf("60s: cfg.AgentOfflineAfter = %v, err = %v", cfg.AgentOfflineAfter, err)
	}
}

func TestAgentGatewayURLDefaultsToPublicHost(t *testing.T) {
	setRequired(t)
	t.Setenv("UNIFIED_PUBLIC_URL", "https://deploy.example.com")
	t.Setenv("UNIFIED_GATEWAY_ADDR", ":9443")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentGatewayURL != "https://deploy.example.com:9443" {
		t.Errorf("AgentGatewayURL = %q", cfg.AgentGatewayURL)
	}

	t.Setenv("UNIFIED_AGENT_GATEWAY_URL", "http://deploy.example.com:8443")
	if _, err := Load(); err == nil {
		t.Error("a plain-http gateway URL was accepted")
	}
}
