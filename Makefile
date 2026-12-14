.PHONY: run build test check hashpw up down migrate-up migrate-down migrate-test seed demo help

-include .env
export

GOOSE_VERSION := v3.30.2
GOOSE := go run github.com/pressly/goose/v3/cmd/goose@$(GOOSE_VERSION)
MIGRATIONS_DIR := internal/store/migrations

help:
	@echo "Available targets:"
	@echo "  run       - build and run the application"
	@echo "  build     - build the application"
	@echo "  test      - run tests"
	@echo "  check     - run format check, vet, and tests"
	@echo "  hashpw    - generate an admin password hash (PASSWORD=...)"
	@echo "  up        - start services (postgres, redis)"
	@echo "  down      - stop services"
	@echo "  migrate-up - run database migrations"
	@echo "  migrate-down - rollback database migrations"
	@echo "  migrate-test - run migrations for tests"
	@echo "  seed      - seed database (not implemented yet)"
	@echo "  demo      - run demo (not implemented yet)"

run:
	go run cmd/app/main.go

build:
	go build -o bin/app cmd/app/main.go

test:
	go test -v ./...

hashpw:
	@go run ./cmd/hashpw "$(PASSWORD)"

check:
	@echo "Checking code formatting..."
	@if [ -z "$(gofmt -l .)" ]; then \
		echo "✓ gofmt check passed"; \
	else \
		echo "✗ gofmt check failed:"; \
		gofmt -l .; \
		exit 1; \
	fi
	@echo "Running go vet..."
	@go vet ./... || exit 1
	@echo "Running tests..."
	@go test ./... || exit 1
	@echo "✓ All checks passed"

up:
	docker compose up -d

down:
	docker compose down

migrate-up:
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" up

migrate-down:
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" down

migrate-test:
	$(GOOSE) -dir $(MIGRATIONS_DIR) postgres "$(TEST_DATABASE_URL)" up

seed:
	@echo "not implemented yet"

demo:
	@echo "not implemented yet"
