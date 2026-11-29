package agent

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	agentinstall "github.com/your-org/unified-server/deployments/agent"
)

func TestDistributionServesOnlyKnownFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "unified-agent-linux-amd64"), []byte("binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unified-agent-linux-amd64.sig"), []byte("sig"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "secret"), []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}

	e, _ := httpx.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nopPinger{}, httpx.Options{})
	NewDistribution(agentinstall.Script{Body: []byte("#!/bin/sh\n")}, dir).Register(e)

	for path, want := range map[string]int{
		"/agent/v1/install.sh":                   http.StatusOK,
		"/agent/v1/download/linux/amd64":         http.StatusOK,
		"/agent/v1/download/linux/amd64.sig":     http.StatusOK,
		"/agent/v1/download/linux/arm64":         http.StatusNotFound, // known, not built
		"/agent/v1/download/linux/386":           http.StatusNotFound,
		"/agent/v1/download/linux/..%2Fsecret":   http.StatusNotFound,
		"/agent/v1/download/linux/../../secret":  http.StatusNotFound,
		"/agent/v1/download/linux/amd64.sig.sig": http.StatusNotFound,
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
		}
	}
}

type nopPinger struct{}

func (nopPinger) Ping(context.Context) error { return nil }
