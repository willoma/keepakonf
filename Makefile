BINARY_NAME=keepakonf
GO=go
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS=-ldflags "-X github.com/willoma/keepakonf/internal/version.Version=$(VERSION)"

.PHONY: build test lint lint-fix fmt clean

## build: Build the binary into bin/
build:
	$(GO) build $(LDFLAGS) -o bin/$(BINARY_NAME) ./cmd/keepakonf

## test: Run all suites
test:
	$(GO) run github.com/onsi/ginkgo/v2/ginkgo \
		-r --randomize-all --randomize-suites \
		--fail-on-pending --fail-on-empty --keep-going --race

## lint: Run golangci-lint
lint:
	golangci-lint run ./...

## lint-fix: Run golangci-lint with auto-fix
lint-fix:
	golangci-lint run --fix ./...

## fmt: Format all Go code
fmt:
	gofmt -l -w .

## clean: Remove build artifacts
clean:
	rm -rf bin/ coverage.out

## help: Show this help message
help:
	@echo "Usage: make [target]"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'
