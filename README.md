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
make up                   # generates secrets/master.key, then builds and starts the stack
open http://localhost:3000
```

Develop locally:

```sh
docker compose up -d postgres
make migrate-up                # apply database migrations
make sqlc                      # regenerate apps/api/internal/store after changing SQL
go mod tidy                    # after adding imports
make run-api                   # API on :8080 (/healthz, /readyz, /api/v1/...)
pnpm install
pnpm dev                       # dashboard on :5173, proxies /api to :8080
```

API requests that change state (POST, PUT, PATCH, DELETE) need a CSRF token: call `GET /api/v1/auth/csrf`, keep the `unified_csrf` cookie, and send the token in the `X-CSRF-Token` header.

Run `make help` to list all targets.

## License

Apache-2.0 (proposed).
