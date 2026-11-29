# Unified Server

Self-hosted platform for deploying and operating applications across multiple VPS servers, with an outbound-only Agent on each server.

Status: Phase 0 scaffold. See the technical specification in [spec.md](spec.md).

## Repository layout

| Path | Contents |
|---|---|
| `apps/api` | Control Plane (Go): `cmd/server` (API) and `cmd/worker` (background jobs) |
| `apps/web` | Dashboard (React, TypeScript, Vite) |
| `agent` | VPS Agent (Go) |
| `packages/protocol` | Agent protocol types shared by the API and the Agent (Go) |
| `packages/api-client` | TypeScript API client, generated from OpenAPI |
| `migrations` | PostgreSQL migrations (golang-migrate) |
| `deployments` | Production Compose files, Traefik configuration, example applications |
| `docs` | ADRs, OpenAPI, Agent protocol, security, and deployment guides |

One Go module covers `apps/api`, `agent`, and `packages/protocol`. TypeScript packages use pnpm workspaces.

## Prerequisites

- Go 1.26+
- Node.js 22+ and pnpm 10+
- Docker with Docker Compose v2

## Getting started

Run the full stack in Docker:

```sh
cp .env.example .env      # then set POSTGRES_PASSWORD
make up                   # generates development keys, signs the Agent binaries, builds and starts the stack
make migrate-up           # apply database migrations (also after pulling new ones)
open http://localhost:3000
```

`make dev-secrets` (run by `make up`) creates development-only keys in `secrets/`: the master encryption key, the Agent CA (its key is mounted only into the `signer` container), the Agent Gateway's TLS certificate, and a release signing key that stands in for the release pipeline's (only its public key is mounted into the API). `make agent-dist` builds and signs the Agent binaries into `bin/agent-dist/`, which the API serves. Never use these keys in production.

Develop locally:

```sh
docker compose up -d postgres
make migrate-up                # apply database migrations
make sqlc                      # regenerate apps/api/internal/store after changing SQL
go mod tidy                    # after adding imports
make run-signer                # Certificate Signer on bin/signer.sock
make run-api                   # API on :8080 (/healthz, /readyz, /api/v1/...), Agent Gateway on :8443
pnpm install
pnpm dev                       # dashboard on :5173, proxies /api to :8080
```

### Connect an Agent

On a Linux VPS or VM (systemd, Docker 24+), run the install command from the dashboard: **Servers → Add server → Generate install command**. See [docs/deployment/agent-install.md](docs/deployment/agent-install.md). The machine must reach the URLs in the command, so for a VM on your network set `UNIFIED_PUBLIC_URL` and `UNIFIED_AGENT_GATEWAY_URL` in `.env` to an address it can reach and publish the ports on it.

Without a VM, run the Agent in a container next to the stack (spec 15.3, "Local development"):

1. Generate the install command as above.
2. Copy the `UNIFIED_TOKEN=usrt_...` value from the command and run `make agent-dev TOKEN=usrt_...`.
3. The server page turns **Online** within a few seconds. Follow the Agent with `make agent-dev-logs`.

The container mounts the Docker socket, so the Agent has root-equivalent access to your Docker daemon. `make agent-dev-reset` removes it with its key and certificate; to register it again, generate a new command. Set `UNIFIED_AGENT_CERT_TTL=10m` in `.env` and restart `signer` to watch automatic certificate renewal.

API requests that change state (POST, PUT, PATCH, DELETE) need a CSRF token: call `GET /api/v1/auth/csrf`, keep the `unified_csrf` cookie, and send the token in the `X-CSRF-Token` header.

Run `make help` to list all targets.

## License

Apache-2.0 (proposed).
