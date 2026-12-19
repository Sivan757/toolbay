.DEFAULT_GOAL := help

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/Sivan757/toolbay/internal/config.AppVersion=$(VERSION)

.PHONY: help dev-backend dev-web sync-cli gen-contracts build-web build-bin build test lint docker-build up-stack down-stack status-stack

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*##"; printf "Usage: make <target>\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*?##/ {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev-backend: sync-cli ## Run Go backend server locally
	go run ./cmd/toolbay

dev-web: ## Run Vite frontend dev server
	cd web && npm run dev

sync-cli: ## Sync SKILL.md and pack toolbay-cli.tgz into internal/skills/
	./scripts/sync-cli.sh

gen-contracts: ## Regenerate openapi.v2.json and generated Web/CLI API clients
	go run ./cmd/gen-openapi > openapi.v2.json
	node ./scripts/gen-api-clients.mjs

build-web: ## Build Studio web SPA into internal/webui/dist/
	cd web && npm run build
	@[ -f internal/webui/dist/.gitkeep ] || : > internal/webui/dist/.gitkeep

build-bin: sync-cli ## Compile toolbay binary into build/toolbay
	@mkdir -p build
	go build -trimpath -ldflags="$(LDFLAGS)" -o build/toolbay ./cmd/toolbay

build: sync-cli build-web build-bin ## Full-stack build (sync CLI/Skill, build web, compile Go binary)

test: sync-cli ## Run Go tests, CLI tests, and web TypeScript check
	go test -count=1 ./...
	cd cli && npm test
	cd web && npx tsc -b

lint: sync-cli ## Run go vet and web TypeScript check
	go vet ./...
	cd web && npx tsc -b

docker-build: ## Build local Docker image from root Dockerfile
	docker build --build-arg VERSION=$(VERSION) -t toolbay:local .

up-stack: ## Start PocketBase + ToolBay stack via docker-compose.pb.yml
	docker compose -f docker-compose.pb.yml up -d

down-stack: ## Stop and remove PocketBase + ToolBay stack containers
	docker compose -f docker-compose.pb.yml down

status-stack: ## Show status of PocketBase + ToolBay stack containers
	docker compose -f docker-compose.pb.yml ps
