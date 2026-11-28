// Command agent runs the Unified Server VPS Agent.
//
// The Agent connects outbound to the Control Plane over mTLS and never
// listens on a network port (spec 3.3, 7.1).
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/your-org/unified-server/packages/protocol"
)

// version is set at build time with -ldflags "-X main.version=<version>".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("unified-agent %s (protocol %s)\n", version, protocol.Version)
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// TODO(phase-1): register with a one-time token and CSR, then hold the
	// mTLS WebSocket connection to the Control Plane (spec 7.2).
	logger.Info("agent started", "version", version, "protocol", protocol.Version)
	<-ctx.Done()
	logger.Info("agent stopped")
}
