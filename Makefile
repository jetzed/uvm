.PHONY: help fmt fmt-check vet lint test test-race build vuln secrets install-hooks check

EXE_EXT := $(if $(filter Windows_NT,$(OS)),.exe,)

help:
	@echo "UVM task runner (single entry point)"
	@echo "  make check         - Run fmt-check, vet, test, and build"
	@echo "  make fmt           - Format Go sources with gofmt"
	@echo "  make fmt-check     - Fail if any Go file is unformatted"
	@echo "  make vet           - Run go vet ./..."
	@echo "  make lint          - Run golangci-lint (requires golangci-lint v2)"
	@echo "  make test          - Run unit tests with coverage"
	@echo "  make test-race     - Run unit tests with race detector (POSIX/CGO)"
	@echo "  make build         - Build ./cmd/uvm into ./bin/uvm$(EXE_EXT)"
	@echo "  make vuln          - Run govulncheck (requires govulncheck)"
	@echo "  make secrets       - Scan git history and working tree with gitleaks"
	@echo "  make install-hooks - Configure git to use .githooks"

fmt:
	gofmt -w .

fmt-check:
	go run ./scripts/fmtcheck

vet:
	go vet ./...

lint:
	golangci-lint run ./...

test:
	go test -cover ./...

test-race:
	go test -race -cover ./...

build:
	go build -o bin/uvm$(EXE_EXT) ./cmd/uvm

vuln:
	govulncheck ./...

secrets:
	gitleaks detect --source . --redact

install-hooks:
	git config core.hooksPath .githooks

check: fmt-check vet test build
