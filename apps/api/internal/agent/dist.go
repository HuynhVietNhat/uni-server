package agent

import (
	"crypto/ed25519"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	agentinstall "github.com/your-org/unified-server/deployments/agent"
)

// Architectures the Agent is built for (spec 2.2).
var architectures = []string{"amd64", "arm64"}

// Distribution serves the install script and the Agent binaries on the main
// HTTPS endpoint (spec 6.16). These files are public and contain no secrets.
//
// The Control Plane only distributes binaries: it cannot sign them. The
// install script and installed Agents verify the release pipeline's
// signature, so serving a tampered binary makes installation fail.
type Distribution struct {
	script []byte
	dir    string
}

// NewDistribution serves script and the binaries in dir, named
// unified-agent-linux-<arch> with a detached signature in <name>.sig.
func NewDistribution(script agentinstall.Script, dir string) *Distribution {
	return &Distribution{script: script.Body, dir: dir}
}

// Register mounts the endpoints on e, outside /api/v1.
func (d *Distribution) Register(e *echo.Echo) {
	e.GET("/agent/v1/install.sh", d.installScript)
	e.GET("/agent/v1/download/linux/:file", d.download)
}

func (d *Distribution) installScript(c echo.Context) error {
	h := c.Response().Header()
	// The script embeds the current gateway fingerprint and release key.
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	return c.Blob(http.StatusOK, "text/x-shellscript; charset=utf-8", d.script)
}

// download serves unified-agent-linux-<arch> and its signature. Only the
// four known file names are accepted, so the path never reaches outside dir.
func (d *Distribution) download(c echo.Context) error {
	file := c.Param("file")
	arch, isSig := strings.CutSuffix(file, ".sig")
	if !isKnownArch(arch) {
		return httpx.NewError(http.StatusNotFound, "NOT_FOUND", "Unknown architecture; amd64 and arm64 are available")
	}
	path := filepath.Join(d.dir, binaryName(arch))
	if isSig {
		path += ".sig"
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return httpx.NewError(http.StatusNotFound, "AGENT_BINARY_MISSING",
			"This Control Plane has no signed Agent binary for linux/"+arch)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-cache")
	c.Response().Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(path))
	c.Response().Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(c.Response(), c.Request(), "", info.ModTime(), f)
	return nil
}

// CheckBinaries logs, at startup, whether each binary is present and signed
// by the release key, so an administrator notices before an install fails.
func (d *Distribution) CheckBinaries(key ed25519.PublicKey, logger *slog.Logger) {
	for _, arch := range architectures {
		path := filepath.Join(d.dir, binaryName(arch))
		binary, err := os.ReadFile(path)
		if err != nil {
			logger.Warn("agent binary unavailable; installs on this architecture will fail", "arch", arch, "path", path, "error", err)
			continue
		}
		sig, err := os.ReadFile(path + ".sig")
		if err != nil || !ed25519.Verify(key, binary, sig) {
			logger.Error("agent binary signature does not verify with the release key; installs will refuse it", "arch", arch, "path", path)
			continue
		}
		logger.Info("agent binary available", "arch", arch, "bytes", len(binary))
	}
}

func binaryName(arch string) string {
	return "unified-agent-linux-" + arch
}

func isKnownArch(arch string) bool {
	for _, a := range architectures {
		if a == arch {
			return true
		}
	}
	return false
}
