# syntax=docker/dockerfile:1

# Control Plane images: build with --target api | worker | signer | web.
# The Agent is distributed as a binary (see `make build-agent`), not as an
# image; the agent-dev target exists only for local development (spec 15.3).

# ---- Go build ----
FROM golang:1.26-alpine AS go-build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY packages/protocol ./packages/protocol
COPY deployments/agent ./deployments/agent
COPY apps/api ./apps/api
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/unified-api ./apps/api/cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/unified-worker ./apps/api/cmd/worker \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/unified-signer ./apps/api/cmd/signer \
 # Mount point of the signer socket volume, owned by the distroless nonroot user.
 && mkdir -p /out/run/unified-signer

# ---- Agent build (local development only) ----
FROM go-build AS agent-build
COPY agent ./agent
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=dev" -o /out/unified-agent ./agent/cmd/agent

# ---- Web build ----
FROM node:22-alpine AS web-build
WORKDIR /src
RUN corepack enable
COPY package.json pnpm-workspace.yaml pnpm-lock.yaml ./
COPY apps/web/package.json apps/web/
COPY packages/api-client/package.json packages/api-client/
RUN pnpm install --frozen-lockfile
COPY apps/web apps/web
COPY packages/api-client packages/api-client
RUN pnpm --filter @unified/web build

# ---- Runtime images ----
FROM gcr.io/distroless/static-debian12:nonroot AS api
COPY --from=go-build /out/unified-api /usr/local/bin/unified-api
COPY --from=go-build --chown=65532:65532 /out/run/unified-signer /run/unified-signer
EXPOSE 8080 8443
ENTRYPOINT ["/usr/local/bin/unified-api"]

FROM gcr.io/distroless/static-debian12:nonroot AS worker
COPY --from=go-build /out/unified-worker /usr/local/bin/unified-worker
ENTRYPOINT ["/usr/local/bin/unified-worker"]

# The only image that holds the Agent CA key (spec 3.2).
FROM gcr.io/distroless/static-debian12:nonroot AS signer
COPY --from=go-build /out/unified-signer /usr/local/bin/unified-signer
COPY --from=go-build --chown=65532:65532 /out/run/unified-signer /run/unified-signer
ENTRYPOINT ["/usr/local/bin/unified-signer"]

FROM nginx:1.27-alpine AS web
COPY apps/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=web-build /src/apps/web/dist /usr/share/nginx/html

# Development only: runs the Agent in the foreground with the Docker socket
# mounted (spec 15.3, "Local development"). Production Agents run natively
# under systemd.
FROM alpine:3.22 AS agent-dev
COPY --from=agent-build /out/unified-agent /usr/local/bin/unified-agent
ENTRYPOINT ["/bin/sh", "-c", "unified-agent register && exec unified-agent run"]
