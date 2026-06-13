.PHONY: help build test test-int test-load lint fmt migrate run docker clean

GO := go
GOFLAGS := -v
BINARY := gateway
DOCKER_IMAGE := ghalangwh/api-gateway

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

build: ## Build the binary
	$(GO) build $(GOFLAGS) -o bin/$(BINARY) cmd/server/main.go

test: ## Run unit tests
	$(GO) test $(GOFLAGS) -race -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

test-int: ## Run integration tests
	$(GO) test $(GOFLAGS) -tags=integration ./test/integration/...

test-load: ## Run load tests
	k6 run test/load/smoke.js

lint: ## Run linter
	golangci-lint run --timeout 5m

fmt: ## Format code
	$(GO) fmt ./...
	gofumpt -l -w .

migrate: ## Run database migrations
	$(GO) run cmd/migrate/main.go up

run: ## Run locally
	$(GO) run cmd/server/main.go

docker: ## Build Docker image
	docker build -t $(DOCKER_IMAGE):latest .

docker-push: docker ## Push Docker image
	docker push $(DOCKER_IMAGE):latest

clean: ## Clean build artifacts
	rm -rf bin/ coverage.out

.DEFAULT_GOAL := help
