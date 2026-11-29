// Command signer runs the Certificate Signer (spec 3.2).
//
// It is the only process that holds the Agent CA private key. It listens on
// a Unix socket shared with the API and signs Agent CSRs, rate-limited and
// logged. It cannot issue CA or server certificates.
//
// Environment:
//
//   - UNIFIED_AGENT_CA_CERT_FILE: PEM CA certificate (required).
//   - UNIFIED_AGENT_CA_KEY_FILE: PEM CA private key (required).
//   - UNIFIED_SIGNER_SOCKET: Unix socket path (default /run/unified-signer/signer.sock).
//   - UNIFIED_AGENT_CERT_TTL: Agent certificate lifetime (default 720h = 30 days).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/time/rate"

	"github.com/your-org/unified-server/apps/api/internal/pki"
)

const (
	defaultSocket = "/run/unified-signer/signer.sock"
	// At most one certificate per second on average, with bursts of 20 (for
	// example when many Agents renew after a restore).
	issueRate  = rate.Limit(1)
	issueBurst = 20
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("signer exited", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	certFile := os.Getenv("UNIFIED_AGENT_CA_CERT_FILE")
	keyFile := os.Getenv("UNIFIED_AGENT_CA_KEY_FILE")
	if certFile == "" || keyFile == "" {
		return errors.New("UNIFIED_AGENT_CA_CERT_FILE and UNIFIED_AGENT_CA_KEY_FILE are required")
	}
	socket := os.Getenv("UNIFIED_SIGNER_SOCKET")
	if socket == "" {
		socket = defaultSocket
	}
	ttl := pki.DefaultCertificateTTL
	if v := os.Getenv("UNIFIED_AGENT_CERT_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Minute {
			return fmt.Errorf("UNIFIED_AGENT_CERT_TTL must be a duration of at least 1m, got %q", v)
		}
		ttl = d
	}

	ca, err := pki.LoadCA(certFile, keyFile)
	if err != nil {
		return err
	}

	// A socket left by a previous run would make Listen fail.
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stale socket: %w", err)
	}
	ln, err := net.Listen("unix", socket)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", socket, err)
	}
	// Only the owner (the API and signer run as the same non-root user) may connect.
	if err := os.Chmod(socket, 0o600); err != nil {
		return fmt.Errorf("chmod socket: %w", err)
	}

	srv := &http.Server{
		Handler:           pki.SignerHandler(ca, ttl, rate.NewLimiter(issueRate, issueBurst), logger),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("signer listening", "socket", socket, "certificate_ttl", ttl.String())
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	logger.Info("signer stopped")
	return nil
}
