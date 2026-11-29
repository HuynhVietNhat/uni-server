// Command server runs the Unified Server Control Plane API.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/your-org/unified-server/apps/api/internal/agent"
	"github.com/your-org/unified-server/apps/api/internal/auth"
	"github.com/your-org/unified-server/apps/api/internal/encryption"
	"github.com/your-org/unified-server/apps/api/internal/pki"
	"github.com/your-org/unified-server/apps/api/internal/platform/config"
	"github.com/your-org/unified-server/apps/api/internal/platform/database"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/apps/api/internal/project"
	"github.com/your-org/unified-server/apps/api/internal/runtime"
	"github.com/your-org/unified-server/apps/api/internal/server"
	"github.com/your-org/unified-server/apps/api/internal/store"
	agentinstall "github.com/your-org/unified-server/deployments/agent"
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

	// The API holds the Agent CA certificate, never its key: only the
	// Certificate Signer can issue Agent certificates (spec 3.2, 12.10).
	agentCA, err := pki.LoadCertificate(cfg.AgentCACertFile)
	if err != nil {
		return err
	}
	gatewayCert, err := tls.LoadX509KeyPair(cfg.GatewayCertFile, cfg.GatewayKeyFile)
	if err != nil {
		return fmt.Errorf("load Agent Gateway certificate: %w", err)
	}
	gatewayFingerprint := pki.Fingerprint(gatewayCert.Certificate[0])

	// The Control Plane holds only the release public key; binaries are
	// signed by the release pipeline (spec 12.4).
	releaseKeyPEM, err := os.ReadFile(cfg.ReleasePublicKeyFile)
	if err != nil {
		return fmt.Errorf("read release public key: %w", err)
	}
	installScript, err := agentinstall.Render(agentinstall.Params{
		ControlPlaneURL:     cfg.PublicURL,
		GatewayURL:          cfg.AgentGatewayURL,
		GatewayFingerprint:  gatewayFingerprint,
		ReleasePublicKeyPEM: releaseKeyPEM,
	})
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

	hub := agent.NewHub()
	server.NewHandler(pool, hub).Register(api, authHandler.RequireSession)
	agent.NewHandler(pool, hub, cfg.PublicURL).Register(api, authHandler.RequireSession)
	runtime.NewHandler(store.New(pool), agent.NewOperator(hub, logger)).Register(api, authHandler.RequireSession)

	gateway := agent.NewGateway(pool, hub, pki.NewClient(cfg.SignerSocket), logger, agent.GatewayOptions{
		OfflineAfter: cfg.AgentOfflineAfter,
	})
	go gateway.RunOfflineSweeper(ctx)

	dist := agent.NewDistribution(installScript, cfg.AgentDistDir)
	dist.Register(e)
	dist.CheckBinaries(installScript.ReleaseKey, logger)
	logger.Info("agent install script ready",
		"url", cfg.PublicURL+"/agent/v1/install.sh",
		"gateway_url", cfg.AgentGatewayURL,
		"release_key_sha256", installScript.ReleaseKeyFingerprint,
	)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           e,
		ReadHeaderTimeout: 10 * time.Second,
	}
	// The Agent Gateway terminates mTLS itself (spec 7.1); a reverse proxy in
	// front of it must pass TLS through.
	gatewaySrv := &http.Server{
		Addr:              cfg.GatewayAddr,
		Handler:           gateway.Handler(),
		TLSConfig:         agent.TLSConfig(gatewayCert, agentCA),
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	errCh := make(chan error, 2)
	go func() {
		logger.Info("api listening",
			"addr", cfg.HTTPAddr,
			"master_key_version", keyring.CurrentVersion(),
			"agent_protocol", protocol.Version,
		)
		errCh <- srv.ListenAndServe()
	}()
	go func() {
		logger.Info("agent gateway listening", "addr", cfg.GatewayAddr, "certificate_sha256", gatewayFingerprint)
		errCh <- gatewaySrv.ListenAndServeTLS("", "")
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Shutdown does not wait for hijacked WebSocket connections; Agents
	// reconnect to the next instance.
	if err := errors.Join(srv.Shutdown(shutdownCtx), gatewaySrv.Shutdown(shutdownCtx)); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	logger.Info("api stopped")
	return nil
}
