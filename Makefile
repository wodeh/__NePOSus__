.PHONY: all build test lint fmt ent-generate migrate-up migrate-down docker-up docker-down run-api run-worker clean

APP_NAME=nexus-pos
GO=go
DOCKER_COMPOSE=docker-compose

all: build

build:
	@echo "Building API server..."
	$(GO) build -o bin/api ./cmd/api
	@echo "Building sync worker..."
	$(GO) build -o bin/sync-worker ./cmd/sync-worker

test:
	$(GO) test -v -race ./...

test-unit:
	$(GO) test -v ./internal/...

test-integration:
	$(GO) test -v -tags=integration ./tests/integration/...

fmt:
	$(GO) fmt ./...

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not installed. Run: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"; \
		exit 1; \
	fi

ent-generate:
	$(GO) generate ./ent/...

migrate-create:
	@echo "Usage: make migrate-create name=create_users"
	migrate create -ext sql -dir database/migrations -seq $(name)

migrate-up:
	migrate -path database/migrations -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path database/migrations -database "$(DATABASE_URL)" down 1

migrate-force:
	migrate -path database/migrations -database "$(DATABASE_URL)" force $(version)

docker-up:
	$(DOCKER_COMPOSE) up -d

docker-down:
	$(DOCKER_COMPOSE) down -v

docker-logs:
	$(DOCKER_COMPOSE) logs -f

run-api:
	$(GO) run ./cmd/api

run-worker:
	$(GO) run ./cmd/sync-worker

dev: docker-up
	@echo "Waiting for services..."
	@sleep 5
	$(MAKE) migrate-up
	$(MAKE) run-api

clean:
	rm -rf bin/
	$(GO) clean -cache

deps:
	$(GO) mod tidy
	$(GO) mod verify
