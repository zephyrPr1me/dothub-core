SHELL := /bin/bash

# ── Project identity ──────────────────────────────────────────────────────────
APP_NAME  := dothub
CMD_PATH  := ./cmd/dothub
BUILD_DIR := ./bin
MODULE    := github.com/zephyrPr1me/dothub-core

# ── Build metadata injected via ldflags ───────────────────────────────────────
VERSION    := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT     := $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_TIME := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

LDFLAGS := -s -w \
	-X main.version=$(VERSION) \
	-X main.commit=$(COMMIT) \
	-X main.buildTime=$(BUILD_TIME)

# ── Suppress noisy 'git init' hints in test output ───────────────────────────
# Tests spin up temporary git repos; this silences the defaultBranch advisory.
export GIT_CONFIG_GLOBAL := /dev/null

.PHONY: all build install run test test-race cover lint fmt vet tidy snapshot clean help

## all: fmt → vet → test → build  (default target)
all: fmt vet test build

## build: compile the binary to ./bin/dothub
build:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME) $(CMD_PATH)
	@echo "Built $(BUILD_DIR)/$(APP_NAME) ($(VERSION))"

## install: install dothub to GOPATH/bin via go install
install:
	CGO_ENABLED=0 go install -ldflags "$(LDFLAGS)" $(CMD_PATH)
	@echo "Installed $(APP_NAME) to $$(go env GOPATH)/bin"

## run: run the CLI without building a binary first
run:
	go run -ldflags "$(LDFLAGS)" $(CMD_PATH)

## test: run all tests  (-count=1 disables caching)
test:
	go test -count=1 ./...

## test-race: run all tests with the data-race detector
test-race:
	go test -race -count=1 ./...

## cover: generate a per-package coverage report in the terminal
cover:
	go test -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
	@echo ""
	@echo "HTML report:  make cover-html"

## cover-html: open an HTML coverage report in the browser
cover-html: coverage.out
	go tool cover -html=coverage.out -o coverage.html
	@echo "Saved to coverage.html"

coverage.out:
	go test -count=1 -coverprofile=coverage.out ./...

## fmt: format all Go source files  (-s simplifies composite literals)
fmt:
	gofmt -s -w .

## vet: run Go's built-in static analyser
vet:
	go vet ./...

## lint: run golangci-lint if present, fall back to go vet
lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not found — falling back to go vet"; \
		go vet ./...; \
	fi

## tidy: clean up go.mod and go.sum
tidy:
	go mod tidy

## snapshot: build + run a quick self-test of the binary (help + version)
snapshot: build
	@echo ""
	@$(BUILD_DIR)/$(APP_NAME) --version
	@echo ""
	@$(BUILD_DIR)/$(APP_NAME) help
	@echo ""
	@echo "Snapshot OK"

## clean: remove build artifacts and coverage files
clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html

## help: list all available targets
help:
	@echo "dothub — available make targets"
	@echo ""
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  make /'
	@echo ""
