# Installing the Agent

The Agent is a static Go binary that runs on each managed VPS under systemd (spec 15.3). It connects outbound to the Control Plane's Agent Gateway over mTLS and opens no port on the VPS.

> **The Agent gets root-equivalent control of the VPS.** It uses the Docker socket, which can start privileged containers and read any file on the host. Install it only on servers that Unified Server should manage.

## Requirements

- Linux with systemd: Ubuntu 22.04 or 24.04, Debian 12 (RHEL-compatible 9 best effort), amd64 or arm64.
- Docker Engine 24 or later with the Compose v2 plugin.
- `curl` and OpenSSL 3.0 or later (`openssl`), used to verify the Agent's signature.
- Outbound HTTPS to the Control Plane: the dashboard URL (install script and binaries) and the Agent Gateway (default port 8443). No inbound port is needed.

## Install

1. In the dashboard, open **Servers → Add server**, then **Generate install command**. The command contains a one-time token that expires after one hour.
2. Before running it the first time from a Control Plane, check the release key (see [Verifying the install script](#verifying-the-install-script)).
3. Run the command on the VPS as a user with sudo:

   ```sh
   curl -fsSL https://<control-plane>/agent/v1/install.sh | sudo UNIFIED_TOKEN=<token> sh
   ```

The script checks the requirements, creates the `unified-agent` system user (in the `docker` group), downloads the binary for the architecture, **verifies its Ed25519 signature**, writes the configuration and systemd unit, registers the Agent, and starts it. The server turns **Online** in the dashboard.

Installed files:

| Path | Owner and mode | Content |
|---|---|---|
| `/usr/local/bin/unified-agent` | root:root 0755 | Agent binary (`unified-agent.previous` keeps the version before the last upgrade) |
| `/etc/unified-agent/agent.yaml` | root:unified-agent 0640 | Agent Gateway URL and pinned certificate fingerprint |
| `/etc/unified-agent/policy.yaml` | root:root 0644 | Local deployment policy (spec 12.6); kept on reinstall |
| `/etc/unified-agent/release.pub` | root:root 0644 | Release public key pinned at installation |
| `/var/lib/unified-agent/` | unified-agent 0700 | Private key (0600) and certificate |
| `/etc/systemd/system/unified-agent.service` | root:root 0644 | systemd unit with sandboxing |

## Operate

| Task | Command |
|---|---|
| Logs | `journalctl -u unified-agent` |
| Upgrade (keeps the Agent's identity) | `curl -fsSL https://<control-plane>/agent/v1/install.sh \| sudo sh -s -- --upgrade` |
| Roll back the last upgrade | `curl -fsSL https://<control-plane>/agent/v1/install.sh \| sudo sh -s -- --rollback` |
| Re-register after a revocation | Generate a new install command and run it |
| Uninstall | `curl -fsSL https://<control-plane>/agent/v1/install.sh \| sudo sh -s -- --uninstall` |

An upgrade whose new binary does not start is rolled back automatically. Uninstalling does not revoke the Agent: revoke it in the dashboard as well.

## How binaries are trusted

- Release binaries are signed with an **Ed25519 key that belongs to the release pipeline**. The Control Plane holds only the public key (`UNIFIED_RELEASE_PUBLIC_KEY_FILE`) and serves the binaries and signatures from `UNIFIED_AGENT_DIST_DIR`; it cannot sign.
- The install script verifies every binary with `openssl pkeyutl -verify` before installing it, and stops if verification fails.
- At installation the key is pinned in `/etc/unified-agent/release.pub`. `--upgrade` verifies new binaries against the **pinned** key, not the key served with the script.
- At startup the API logs whether each binary in the distribution directory verifies with the release key.

### Verifying the install script

The install script is itself served by the Control Plane. Before running it the first time, compare the release key fingerprint printed in its header (and in its first output line) with the fingerprint published for your Unified Server release:

```sh
curl -fsSL https://<control-plane>/agent/v1/install.sh | grep -m1 -A2 'check that the'
```

### Remaining risk

`--upgrade` runs a script downloaded from the Control Plane as root. The pinned key stops a compromised Control Plane from installing a binary through an honest script, but a compromised Control Plane can serve a modified script that skips verification. Until signed self-update (P1, spec 12.4) moves verification into the installed Agent, read the script, or check it against the published release, before running `--upgrade` after any suspected compromise.

## Release signing

Development keys are created by `make dev-secrets` (`secrets/release-signing.key`); `make agent-dist` builds, signs, and verifies the binaries in `bin/agent-dist/`. A release pipeline does the same with its own key:

```sh
go run ./agent/cmd/release-sign keygen --private release.key --public release.pub   # once, kept by the pipeline
make agent-dist RELEASE_KEY=/path/to/release.key RELEASE_PUBLIC_KEY=/path/to/release.pub VERSION=1.2.3
go run ./agent/cmd/release-sign fingerprint --public release.pub                      # publish this value
```

Ship `release.pub` and the signed binaries with the Control Plane; never the private key.
