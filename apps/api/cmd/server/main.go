// Command server runs the Unified Server Control Plane API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/your-org/unified-server/apps/api/internal/auth"
	"github.com/your-org/unified-server/apps/api/internal/encryption"
	"github.com/your-org/unified-server/apps/api/internal/platform/config"
	"github.com/your-org/unified-server/apps/api/internal/platform/database"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/apps/api/internal/project"
	"github.com/your-org/unified-server/packages/protocol"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("api exited", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Load the master key at startup so that a missing or invalid key fails
	// fast instead of on the first secret write.
	masterKey, err := encryption.LoadKeyFile(cfg.MasterKeyFile)
	if err != nil {
		return err
	}
	keyring, err := encryption.NewKeyring(masterKey)
	clear(masterKey)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	e, api := httpx.New(logger, pool, httpx.Options{SecureCookies: cfg.SecureCookies})
	authHandler := auth.NewHandler(pool, auth.Options{
		SessionTTL:    cfg.SessionTTL,
		SecureCookies: cfg.SecureCookies,
	})
	authHandler.Register(api)
	project.NewHandler(pool).Register(api, authHandler.RequireSession)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           e,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening",
			"addr", cfg.HTTPAddr,
			"master_key_version", keyring.CurrentVersion(),
			"agent_protocol", protocol.Version,
		)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	logger.Info("api stopped")
	return nil
}
