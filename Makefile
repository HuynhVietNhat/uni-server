-include .env

GO ?= go
BIN := bin
VERSION ?= dev
DATABASE_URL ?= postgres://unified:$(POSTGRES_PASSWORD)@postgres:5432/unified?sslmode=disable
COMPOSE_NETWORK ?= unified-server_default
MIGRATE := docker run --rm -v "$(CURDIR)/migrations:/migrations" --network $(COMPOSE_NETWORK) migrate/migrate

.DEFAULT_GOAL := help
.PHONY: help build build-api build-worker build-agent test vet fmt sqlc run-api web-install web-dev web-build \
	dev-secrets up down logs migrate-up migrate-down migrate-new clean

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

build: build-api build-worker build-agent ## Build all Go binaries

build-api: ## Build the API server
	$(GO) build -o $(BIN)/unified-api ./apps/api/cmd/server

build-worker: ## Build the worker
	$(GO) build -o $(BIN)/unified-worker ./apps/api/cmd/worker

build-agent: ## Build the Agent for linux/amd64 and linux/arm64
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -ldflags "-X main.version=$(VERSION)" -o $(BIN)/unified-agent-linux-amd64 ./agent/cmd/agent
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -ldflags "-X main.version=$(VERSION)" -o $(BIN)/unified-agent-linux-arm64 ./agent/cmd/agent

test: ## Run Go tests
	$(GO) test ./...

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Format Go code
	gofmt -w apps agent packages

sqlc: ## Generate Go code from SQL queries (apps/api/internal/store)
	docker run --rm --user "$$(id -u):$$(id -g)" -v "$(CURDIR):/src" -w /src sqlc/sqlc generate

run-api: dev-secrets ## Run the API locally against the Compose database (stop the api container first)
	UNIFIED_DATABASE_URL="postgres://unified:$(POSTGRES_PASSWORD)@localhost:5432/unified?sslmode=disable" \
	UNIFIED_MASTER_KEY_FILE=secrets/master.key \
	UNIFIED_SECURE_COOKIES=false \
	$(GO) run ./apps/api/cmd/server

web-install: ## Install TypeScript dependencies
	pnpm install

web-dev: ## Start the web dev server on :5173
	pnpm --filter @unified/web dev

web-build: ## Build the web app
	pnpm --filter @unified/web build

dev-secrets: ## Generate a development master key (development only)
	@mkdir -p secrets
	@test -f secrets/master.key || (openssl rand -base64 32 > secrets/master.key && chmod 644 secrets/master.key && echo "created secrets/master.key")

up: dev-secrets ## Start the local stack with Docker Compose
	docker compose up -d --build

down: ## Stop the local stack
	docker compose down

logs: ## Follow logs of the local stack
	docker compose logs -f

migrate-up: ## Apply all pending migrations
	$(MIGRATE) -path=/migrations -database "$(DATABASE_URL)" up

migrate-down: ## Roll back the last migration
	$(MIGRATE) -path=/migrations -database "$(DATABASE_URL)" down 1

migrate-new: ## Create a migration pair: make migrate-new name=create_users
	@test -n "$(name)" || (echo "usage: make migrate-new name=<description>" && exit 1)
	docker run --rm --user "$$(id -u):$$(id -g)" -v "$(CURDIR)/migrations:/migrations" migrate/migrate create -ext sql -dir /migrations -seq $(name)

clean: ## Remove build output
	rm -rf $(BIN) apps/web/dist
