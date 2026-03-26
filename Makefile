.PHONY: all build test lint fmt vet run migrate-up migrate-down migrate-create \
        docker-build docker-push compose-up compose-down compose-logs \
        generate swagger clean help

# --- Variables ---
APP_NAME     := simple-dms
GO           := go
GOFLAGS      := -v
BINARY       := bin/$(APP_NAME)
DOCKER_REPO  ?= ghcr.io/your-org/$(APP_NAME)
VERSION      := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS      := -s -w -X main.version=$(VERSION)

DB_URL       ?= postgres://simpledms:localdev@localhost:5432/simple_dms?sslmode=disable
MIGRATE      := migrate -path migrations -database "$(DB_URL)"

# --- Default ---
all: lint test build

# --- Build ---
build:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/server

run: build
	$(BINARY)

clean:
	rm -rf bin/ coverage.out

# --- Code Quality ---
test:
	$(GO) test $(GOFLAGS) -race -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

test-integration:
	$(GO) test $(GOFLAGS) -race -tags=integration ./...

lint:
	golangci-lint run ./...

fmt:
	gofumpt -w .
	$(GO) mod tidy

vet:
	$(GO) vet ./...

# --- Code Generation ---
swagger:
	swag init -g cmd/server/main.go -o docs --parseDependency --parseInternal

generate:
	$(GO) generate ./...

# --- Database Migrations ---
migrate-up:
	$(MIGRATE) up

migrate-down:
	$(MIGRATE) down 1

migrate-force:
	$(MIGRATE) force $(V)

migrate-create:
	$(MIGRATE) create -ext sql -dir migrations -seq $(NAME)

# --- Docker ---
docker-build:
	docker build -t $(DOCKER_REPO):$(VERSION) -t $(DOCKER_REPO):latest \
		-f deploy/docker/Dockerfile .

docker-push:
	docker push $(DOCKER_REPO):$(VERSION)
	docker push $(DOCKER_REPO):latest

# --- Docker Compose (local dev) ---
compose-up:
	docker compose up -d --build

compose-down:
	docker compose down

compose-logs:
	docker compose logs -f app

compose-migrate:
	docker compose run --rm migrate

compose-reset:
	docker compose down -v
	docker compose up -d --build

# --- Help ---
help:
	@echo "Targets:"
	@echo "  build            Build the Go binary"
	@echo "  run              Build and run locally"
	@echo "  test             Run unit tests with coverage"
	@echo "  test-integration Run integration tests"
	@echo "  lint             Run golangci-lint"
	@echo "  fmt              Format code with gofumpt"
	@echo "  vet              Run go vet"
	@echo "  generate         Run go generate"
	@echo "  migrate-up       Run all pending migrations"
	@echo "  migrate-down     Rollback last migration"
	@echo "  migrate-create   Create new migration (NAME=description)"
	@echo "  docker-build     Build Docker image"
	@echo "  docker-push      Push Docker image"
	@echo "  compose-up       Start local dev environment"
	@echo "  compose-down     Stop local dev environment"
	@echo "  compose-logs     Tail app logs"
	@echo "  compose-reset    Destroy volumes and rebuild"
	@echo "  clean            Remove build artifacts"
