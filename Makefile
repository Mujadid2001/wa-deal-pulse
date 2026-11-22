.PHONY: run build test check up down migrate-up migrate-down migrate-test seed demo help

help:
	@echo "Available targets:"
	@echo "  run       - build and run the application"
	@echo "  build     - build the application"
	@echo "  test      - run tests"
	@echo "  check     - run format check, vet, and tests"
	@echo "  up        - start services (not implemented yet)"
	@echo "  down      - stop services (not implemented yet)"
	@echo "  migrate-up - run database migrations (not implemented yet)"
	@echo "  migrate-down - rollback database migrations (not implemented yet)"
	@echo "  migrate-test - run migrations for tests (not implemented yet)"
	@echo "  seed      - seed database (not implemented yet)"
	@echo "  demo      - run demo (not implemented yet)"

run:
	go run cmd/app/main.go

build:
	go build -o bin/app cmd/app/main.go

test:
	go test -v ./...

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
	@echo "not implemented yet"

down:
	@echo "not implemented yet"

migrate-up:
	@echo "not implemented yet"

migrate-down:
	@echo "not implemented yet"

migrate-test:
	@echo "not implemented yet"

seed:
	@echo "not implemented yet"

demo:
	@echo "not implemented yet"
