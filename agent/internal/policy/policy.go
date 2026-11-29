// Package policy loads the Agent's local deployment policy (spec 12.6). The
// file is root-owned and the Control Plane cannot change it, so a
// compromised Control Plane cannot relax it. Deployment operations check
// container options against it before they run.
package policy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultPath is written by the install script.
const DefaultPath = "/etc/unified-agent/policy.yaml"

// Policy lists the dangerous container options the Agent permits. The zero
// value permits none of them.
type Policy struct {
	AllowPrivileged        bool `yaml:"allow_privileged" json:"allow_privileged"`
	AllowHostNetwork       bool `yaml:"allow_host_network" json:"allow_host_network"`
	AllowHostPID           bool `yaml:"allow_host_pid" json:"allow_host_pid"`
	AllowHostIPC           bool `yaml:"allow_host_ipc" json:"allow_host_ipc"`
	AllowDockerSocketMount bool `yaml:"allow_docker_socket_mount" json:"allow_docker_socket_mount"`
	AllowDevices           bool `yaml:"allow_devices" json:"allow_devices"`
	// AllowedCapabilities may be added with cap_add.
	AllowedCapabilities []string `yaml:"allowed_capabilities" json:"allowed_capabilities"`
	// AllowedBindMountPrefixes are host directories that may be bind-mounted.
	AllowedBindMountPrefixes []string `yaml:"allowed_bind_mount_prefixes" json:"allowed_bind_mount_prefixes"`
}

// Loaded is a policy and where it came from.
type Loaded struct {
	Policy Policy `json:"policy"`
	// Source is the file path, or "default" when no file exists.
	Source string `json:"source"`
}

// Load reads the policy file. A missing file yields the most restrictive
// policy; an invalid file is an error, so a typo never silently relaxes it.
func Load(file string) (Loaded, error) {
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return Loaded{Policy: Policy{}, Source: "default"}, nil
	}
	if err != nil {
		return Loaded{}, fmt.Errorf("policy: read %s: %w", file, err)
	}
	var p Policy
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	// An empty document (only comments) is the default policy.
	if err := dec.Decode(&p); err != nil && !errors.Is(err, io.EOF) {
		return Loaded{}, fmt.Errorf("policy: parse %s: %w", file, err)
	}
	if err := p.validate(); err != nil {
		return Loaded{}, fmt.Errorf("policy: %s: %w", file, err)
	}
	return Loaded{Policy: p, Source: file}, nil
}

func (p Policy) validate() error {
	for _, prefix := range p.AllowedBindMountPrefixes {
		clean := path.Clean(prefix)
		switch {
		case !path.IsAbs(prefix):
			return fmt.Errorf("allowed_bind_mount_prefixes: %q is not an absolute path", prefix)
		case clean == "/":
			return errors.New("allowed_bind_mount_prefixes: \"/\" would allow every host path")
		case clean != strings.TrimRight(prefix, "/"):
			return fmt.Errorf("allowed_bind_mount_prefixes: %q is not a clean path", prefix)
		}
	}
	for _, c := range p.AllowedCapabilities {
		if c == "ALL" || c == "SYS_ADMIN" {
			return fmt.Errorf("allowed_capabilities: %s is equivalent to privileged mode; use allow_privileged", c)
		}
	}
	return nil
}
