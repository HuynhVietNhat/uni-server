// Package config loads Control Plane settings from UNIFIED_* environment
// variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds Control Plane settings.
type Config struct {
	HTTPAddr      string
	DatabaseURL   string
	MasterKeyFile string
	SessionTTL    time.Duration
	SecureCookies bool
}

// Load reads the configuration and reports every invalid or missing value at
// once.
//
//   - UNIFIED_HTTP_ADDR: listen address (default ":8080").
//   - UNIFIED_DATABASE_URL: PostgreSQL URL (required).
//   - UNIFIED_MASTER_KEY_FILE: path to the master encryption key (required).
//   - UNIFIED_SESSION_TTL: session lifetime, e.g. "12h" (default 12h).
//   - UNIFIED_SECURE_COOKIES: "false" only for local HTTP development (default true).
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:      envOr("UNIFIED_HTTP_ADDR", ":8080"),
		DatabaseURL:   os.Getenv("UNIFIED_DATABASE_URL"),
		MasterKeyFile: os.Getenv("UNIFIED_MASTER_KEY_FILE"),
		SessionTTL:    12 * time.Hour,
		SecureCookies: true,
	}

	var errs []error
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("UNIFIED_DATABASE_URL is required"))
	}
	if cfg.MasterKeyFile == "" {
		errs = append(errs, errors.New("UNIFIED_MASTER_KEY_FILE is required"))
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

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
