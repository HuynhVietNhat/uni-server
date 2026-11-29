// Command agent runs the Unified Server VPS Agent.
//
// The Agent connects outbound to the Control Plane over mTLS and never
// listens on a network port (spec 3.3, 7.1).
//
//	unified-agent register [--config FILE] [--token TOKEN]   exchange a one-time token for a certificate
//	unified-agent run [--config FILE]                        connect and serve the Control Plane
//	unified-agent version                                    print the version
//
// The token can also be passed in UNIFIED_TOKEN, which keeps it out of the
// process list.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/your-org/unified-server/agent/internal/config"
	"github.com/your-org/unified-server/agent/internal/docker"
	"github.com/your-org/unified-server/agent/internal/hostinfo"
	"github.com/your-org/unified-server/agent/internal/policy"
	"github.com/your-org/unified-server/agent/internal/registration"
	"github.com/your-org/unified-server/agent/internal/security"
	"github.com/your-org/unified-server/agent/internal/transport"
	"github.com/your-org/unified-server/packages/protocol"
)

// version is set at build time with -ldflags "-X main.version=<version>".
var version = "dev"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "register":
		err = register(logger, args)
	case "run":
		err = run(logger, args)
	case "version", "--version", "-version":
		fmt.Printf("unified-agent %s (protocol %s)\n", version, protocol.Version)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		logger.Error("unified-agent failed", "error", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: unified-agent register|run|version [--config FILE]")
}

func register(logger *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("register", flag.ExitOnError)
	configPath := fs.String("config", config.DefaultPath, "configuration file")
	token := fs.String("token", "", "one-time registration token (default $UNIFIED_TOKEN)")
	force := fs.Bool("force", false, "register again even if a certificate exists")
	_ = fs.Parse(args)
	if *token == "" {
		*token = os.Getenv("UNIFIED_TOKEN")
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	store, err := security.NewStore(cfg.StateDir)
	if err != nil {
		return err
	}
	if _, err := store.Load(); err == nil && !*force {
		logger.Info("already registered; pass --force to register again")
		return nil
	}
	if *token == "" {
		return errors.New("a registration token is required: pass --token or set UNIFIED_TOKEN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	facts := hostinfo.Collect(ctx, docker.New(cfg.DockerSocket))
	resp, err := registration.Register(ctx, cfg, store, *token, version, facts)
	if err != nil {
		return fmt.Errorf("register: %w", err)
	}
	logger.Info("registered", "server_id", resp.ServerID, "agent_id", resp.AgentID, "certificate_expires_at", resp.ExpiresAt)
	return nil
}

func run(logger *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	configPath := fs.String("config", config.DefaultPath, "configuration file")
	_ = fs.Parse(args)

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	store, err := security.NewStore(cfg.StateDir)
	if err != nil {
		return err
	}

	// An invalid policy stops the Agent: running with a policy other than the
	// one the administrator wrote would be worse than not running.
	pol, err := policy.Load(cfg.PolicyFile)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("agent started", "version", version, "protocol", protocol.Version,
		"control_plane", cfg.ControlPlaneURL, "policy", pol.Source)
	err = transport.New(cfg, store, docker.New(cfg.DockerSocket), pol, version, logger).Run(ctx)
	logger.Info("agent stopped")
	return err
}
