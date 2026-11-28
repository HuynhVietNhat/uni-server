// Command worker runs background jobs for the Control Plane.
//
// It shares the codebase and database with the API server (spec 14, 15.1).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// TODO(phase-0): start the River client and register job workers (spec 3.4).
	logger.Info("worker started")
	<-ctx.Done()
	logger.Info("worker stopped")
}
