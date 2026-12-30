BINARY_NAME=keepakonf
GO=go
PKG?=./...
VERSION?=$(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS=-ldflags "-X github.com/willoma/keepakonf/internal/version.Version=$(VERSION)"

.PHONY: build test check lint lint-fix fmt clean help

# Delete targets on error to avoid stale files.
.DELETE_ON_ERROR:

## build: Build the binary into bin/
build: bin/$(BINARY_NAME)

# Rebuild only when a source dependency actually changed: prerequisites
# are the real transitive sources of cmd/keepakonf (in-tree dirs only),
# plus go.mod/go.sum so dep bumps relink. Evaluated only for build
# goals, so `make lint`/`make test` don't pay the `go list` parse cost.
ifneq ($(filter build bin/$(BINARY_NAME),$(or $(MAKECMDGOALS),build)),)
GO_SOURCES := $(addsuffix /*.go,$(filter $(CURDIR)%,$(shell $(GO) list -deps -f '{{.Dir}}' ./cmd/keepakonf)))
endif

# Pure Go build: static binary, and os/user parses /etc/passwd and
# /etc/group directly instead of calling libc/NSS.
bin/$(BINARY_NAME): $(GO_SOURCES) go.mod go.sum
	@mkdir -p $(dir $@)
	CGO_ENABLED=0 $(GO) build $(LDFLAGS) -o $@ ./cmd/keepakonf

## test: Run all suites (scope with PKG=./path/...)
test:
	$(GO) run github.com/onsi/ginkgo/v2/ginkgo \
		-r -p --randomize-all --randomize-suites --trace \
		--fail-on-pending --fail-on-empty --keep-going --race $(PKG)

## check: Lint and test
check: lint test

## lint: Run golangci-lint and check for TODO/FIXME/BUG in non-Go files
lint:
	@command -v golangci-lint > /dev/null || \
		(echo "golangci-lint not found. Install: https://golangci-lint.run" && exit 1)
	golangci-lint run $(PKG)
	@echo "Checking for TODO/FIXME/BUG ..."
	@matches=$$(git grep -nE '(TODO|FIXME|BUG)' -- . \
		':!*.go' ':!rust/' ':!Makefile' ':!.golangci.yml' || true); \
	if [ -n "$$matches" ]; then echo "$$matches"; exit 1; else echo "No TODO/FIXME/BUG found"; fi

## lint-fix: Run golangci-lint with auto-fix (linters and formatters)
lint-fix:
	@command -v golangci-lint > /dev/null || \
		(echo "golangci-lint not found. Install: https://golangci-lint.run" && exit 1)
	golangci-lint run --fix ./...

## fmt: Format Go files
fmt:
	@command -v golangci-lint > /dev/null || \
		(echo "golangci-lint not found. Install: https://golangci-lint.run" && exit 1)
	golangci-lint fmt $(PKG)

## clean: Remove build artifacts
clean:
	rm -rf bin/ coverage.out

## help: Show this help message
help:
	@echo "Usage: make [target]"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'
