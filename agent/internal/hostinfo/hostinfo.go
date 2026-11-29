// Package hostinfo collects the host facts the Agent reports to the Control
// Plane (spec 7.2: machine ID, hostname, OS, architecture).
package hostinfo

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"runtime"
	"strings"

	"github.com/your-org/unified-server/agent/internal/docker"
	"github.com/your-org/unified-server/packages/protocol"
)

// Collect returns the host facts. Docker is optional: when it is not
// reachable, DockerVersion is empty.
func Collect(ctx context.Context, d *docker.Client) protocol.HostFacts {
	hostname, _ := os.Hostname()
	facts := protocol.HostFacts{
		Hostname:     hostname,
		MachineID:    machineID(),
		OSName:       osName(),
		Architecture: runtime.GOARCH,
	}
	if v, err := d.Version(ctx); err == nil {
		facts.DockerVersion = v.Version
	}
	return facts
}

func machineID() string {
	for _, path := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if raw, err := os.ReadFile(path); err == nil {
			if id := strings.TrimSpace(string(raw)); id != "" {
				return id
			}
		}
	}
	return ""
}

func osName() string {
	raw, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return runtime.GOOS
	}
	return parseOSRelease(raw)
}

// parseOSRelease returns PRETTY_NAME, or NAME and VERSION_ID.
func parseOSRelease(raw []byte) string {
	values := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		if ok {
			values[key] = strings.Trim(value, `"'`)
		}
	}
	if v := values["PRETTY_NAME"]; v != "" {
		return v
	}
	return strings.TrimSpace(values["NAME"] + " " + values["VERSION_ID"])
}
