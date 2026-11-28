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
}

func TestLoadReportsAllMissingValues(t *testing.T) {
	t.Setenv("UNIFIED_DATABASE_URL", "")
	t.Setenv("UNIFIED_MASTER_KEY_FILE", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected an error for missing configuration")
	}
	for _, name := range []string{"UNIFIED_DATABASE_URL", "UNIFIED_MASTER_KEY_FILE"} {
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
