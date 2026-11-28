# syntax=docker/dockerfile:1

# Control Plane images: build with --target api | worker | web.
# The Agent is distributed as a binary (see `make build-agent`), not as an image.

# ---- Go build ----
FROM golang:1.26-alpine AS go-build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY packages/protocol ./packages/protocol
COPY apps/api ./apps/api
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/unified-api ./apps/api/cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/unified-worker ./apps/api/cmd/worker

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
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/unified-api"]

FROM gcr.io/distroless/static-debian12:nonroot AS worker
COPY --from=go-build /out/unified-worker /usr/local/bin/unified-worker
ENTRYPOINT ["/usr/local/bin/unified-worker"]

FROM nginx:1.27-alpine AS web
COPY apps/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=web-build /src/apps/web/dist /usr/share/nginx/html
