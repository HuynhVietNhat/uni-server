-include .env

GO ?= go
BIN := bin
VERSION ?= dev
DATABASE_URL ?= postgres://unified:$(POSTGRES_PASSWORD)@postgres:5432/unified?sslmode=disable
COMPOSE_NETWORK ?= unified-server_default
MIGRATE := docker run --rm -v "$(CURDIR)/migrations:/migrations" --network $(COMPOSE_NETWORK) migrate/migrate

.DEFAULT_GOAL := help
.PHONY: help build build-api build-worker build-signer build-agent test vet fmt sqlc run-api run-signer web-install \
	web-dev web-build dev-secrets gateway-fingerprint release-fingerprint agent-dist up down logs agent-dev \
	agent-dev-logs agent-dev-reset migrate-up migrate-down migrate-new clean

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

build: build-api build-worker build-signer build-agent ## Build all Go binaries

build-api: ## Build the API server
	$(GO) build -o $(BIN)/unified-api ./apps/api/cmd/server

build-worker: ## Build the worker
	$(GO) build -o $(BIN)/unified-worker ./apps/api/cmd/worker

build-signer: ## Build the Certificate Signer
	$(GO) build -o $(BIN)/unified-signer ./apps/api/cmd/signer

build-agent: ## Build the Agent for linux/amd64 and linux/arm64
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -ldflags "-X main.version=$(VERSION)" -o $(BIN)/unified-agent-linux-amd64 ./agent/cmd/agent
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -ldflags "-X main.version=$(VERSION)" -o $(BIN)/unified-agent-linux-arm64 ./agent/cmd/agent

# Release pipelines sign with their own key pair (RELEASE_KEY and
# RELEASE_PUBLIC_KEY). Locally the development keys from `make dev-secrets`
# are used.
RELEASE_KEY ?= secrets/release-signing.key
RELEASE_PUBLIC_KEY ?= secrets/release-signing.pub
AGENT_DIST := $(BIN)/agent-dist

agent-dist: dev-secrets build-agent ## Sign the Agent binaries and put them in bin/agent-dist, served by the API
	@mkdir -p $(AGENT_DIST)
	cp $(BIN)/unified-agent-linux-amd64 $(BIN)/unified-agent-linux-arm64 $(AGENT_DIST)/
	$(GO) run ./agent/cmd/release-sign sign --key $(RELEASE_KEY) $(AGENT_DIST)/unified-agent-linux-amd64 $(AGENT_DIST)/unified-agent-linux-arm64
	$(GO) run ./agent/cmd/release-sign verify --public $(RELEASE_PUBLIC_KEY) $(AGENT_DIST)/unified-agent-linux-amd64 $(AGENT_DIST)/unified-agent-linux-arm64

test: ## Run Go tests
	$(GO) test ./...

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Format Go code
	gofmt -w apps agent packages deployments

sqlc: ## Generate Go code from SQL queries (apps/api/internal/store)
	docker run --rm --user "$$(id -u):$$(id -g)" -v "$(CURDIR):/src" -w /src sqlc/sqlc generate

run-api: dev-secrets ## Run the API locally against the Compose database (stop the api container first; start `make run-signer` too)
	UNIFIED_DATABASE_URL="postgres://unified:$(POSTGRES_PASSWORD)@localhost:5432/unified?sslmode=disable" \
	UNIFIED_MASTER_KEY_FILE=secrets/master.key \
	UNIFIED_SECURE_COOKIES=false \
	UNIFIED_PUBLIC_URL=http://localhost:5173 \
	UNIFIED_GATEWAY_CERT_FILE=secrets/gateway.crt \
	UNIFIED_GATEWAY_KEY_FILE=secrets/gateway.key \
	UNIFIED_AGENT_CA_CERT_FILE=secrets/agent-ca.crt \
	UNIFIED_SIGNER_SOCKET=$(BIN)/signer.sock \
	UNIFIED_AGENT_GATEWAY_URL=https://localhost:8443 \
	UNIFIED_RELEASE_PUBLIC_KEY_FILE=secrets/release-signing.pub \
	UNIFIED_AGENT_DIST_DIR=$(AGENT_DIST) \
	$(GO) run ./apps/api/cmd/server

run-signer: dev-secrets ## Run the Certificate Signer locally (socket at bin/signer.sock)
	@mkdir -p $(BIN)
	UNIFIED_AGENT_CA_CERT_FILE=secrets/agent-ca.crt \
	UNIFIED_AGENT_CA_KEY_FILE=secrets/agent-ca.key \
	UNIFIED_SIGNER_SOCKET=$(BIN)/signer.sock \
	$(GO) run ./apps/api/cmd/signer

web-install: ## Install TypeScript dependencies
	pnpm install

web-dev: ## Start the web dev server on :5173
	pnpm --filter @unified/web dev

web-build: ## Build the web app
	pnpm --filter @unified/web build

# The files are world-readable (0644) so that Docker can mount them into the
# nonroot containers. Never use these files in production (spec 12.10).
dev-secrets: ## Generate development keys: master key, Agent CA, Agent Gateway certificate, release signing key
	@mkdir -p secrets
	@test -f secrets/master.key || (openssl rand -base64 32 > secrets/master.key && chmod 644 secrets/master.key && echo "created secrets/master.key")
	@test -f secrets/agent-ca.key || ( \
		openssl ecparam -name prime256v1 -genkey -noout -out secrets/agent-ca.key && \
		openssl req -x509 -new -key secrets/agent-ca.key -sha256 -days 3650 \
			-subj "/CN=Unified Server Agent CA (development)" \
			-addext "basicConstraints=critical,CA:TRUE,pathlen:0" -addext "keyUsage=critical,keyCertSign,cRLSign" \
			-out secrets/agent-ca.crt && \
		chmod 644 secrets/agent-ca.key secrets/agent-ca.crt && echo "created secrets/agent-ca.key and agent-ca.crt")
	@test -f secrets/gateway.key || ( \
		openssl ecparam -name prime256v1 -genkey -noout -out secrets/gateway.key && \
		openssl req -x509 -new -key secrets/gateway.key -sha256 -days 825 \
			-subj "/CN=Unified Server Agent Gateway (development)" \
			-addext "subjectAltName=DNS:localhost,DNS:api,DNS:host.docker.internal,IP:127.0.0.1" \
			-addext "extendedKeyUsage=serverAuth" \
			-out secrets/gateway.crt && \
		chmod 644 secrets/gateway.key secrets/gateway.crt && echo "created secrets/gateway.key and gateway.crt")
	@# The release signing key stands in for the release pipeline's key. Only
	@# the public key is mounted into the API.
	@test -f secrets/release-signing.key || \
		$(GO) run ./agent/cmd/release-sign keygen --private secrets/release-signing.key --public secrets/release-signing.pub

gateway-fingerprint: dev-secrets ## Print the SHA-256 fingerprint of the Agent Gateway certificate (pinned by Agents)
	@openssl x509 -in secrets/gateway.crt -outform DER | openssl dgst -sha256 | awk '{print $$NF}'

release-fingerprint: dev-secrets ## Print the SHA-256 fingerprint of the Agent release signing key
	@$(GO) run ./agent/cmd/release-sign fingerprint --public secrets/release-signing.pub

up: dev-secrets agent-dist ## Start the local stack with Docker Compose
	docker compose up -d --build

down: ## Stop the local stack
	docker compose down

logs: ## Follow logs of the local stack
	docker compose logs -f

agent-dev: dev-secrets ## Start a development Agent in Docker: make agent-dev TOKEN=<token from the install command>
	@test -n "$(TOKEN)" || (echo "usage: make agent-dev TOKEN=usrt_... (the UNIFIED_TOKEN value of the install command)" && exit 1)
	UNIFIED_TOKEN="$(TOKEN)" UNIFIED_AGENT_FINGERPRINT="$$($(MAKE) -s gateway-fingerprint)" \
		docker compose --profile agent up -d --build agent-dev

agent-dev-logs: ## Follow the development Agent's logs
	docker compose --profile agent logs -f agent-dev

agent-dev-reset: ## Remove the development Agent container and its key and certificate
	docker compose --profile agent rm --stop --force agent-dev
	-docker volume rm unified-server_agent-state

migrate-up: ## Apply all pending migrations
	$(MIGRATE) -path=/migrations -database "$(DATABASE_URL)" up

migrate-down: ## Roll back the last migration
	$(MIGRATE) -path=/migrations -database "$(DATABASE_URL)" down 1

migrate-new: ## Create a migration pair: make migrate-new name=create_users
	@test -n "$(name)" || (echo "usage: make migrate-new name=<description>" && exit 1)
	docker run --rm --user "$$(id -u):$$(id -g)" -v "$(CURDIR)/migrations:/migrations" migrate/migrate create -ext sql -dir /migrations -seq $(name)

clean: ## Remove build output
	rm -rf $(BIN) apps/web/dist
