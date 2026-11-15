.PHONY: fmt lint test run build clean swagger setup

GOBIN := $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin)
SWAG := $(shell command -v swag 2>/dev/null || echo $(GOBIN)/swag)
GOIMPORTS := $(shell command -v goimports 2>/dev/null || echo $(GOBIN)/goimports)
GOLANGCI_LINT := $(shell command -v golangci-lint 2>/dev/null || echo $(GOBIN)/golangci-lint)

# First-time setup - install required CLI tools
setup:
	@echo "Installing CLI tools..."
	go install github.com/swaggo/swag/cmd/swag@latest
	go install golang.org/x/tools/cmd/goimports@latest
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@echo "✓ Ready! Run 'make run' to start the server"

# Documentation (generated automatically)
swagger:
	@$(SWAG) init --quiet -g cmd/api/main.go -o docs --parseDependency --parseInternal

# Development - auto-generates swagger before running
run: swagger
	@go run ./cmd/api

# Build - auto-generates swagger before building
build: swagger
	@go build -o bin/api ./cmd/api

# Code quality
fmt:
	@gofmt -w .
	@$(GOIMPORTS) -w .

lint:
	@$(GOLANGCI_LINT) run

# Testing
test:
	@go test -v ./...

test-coverage:
	@go test -coverprofile=coverage.out ./...
	@go tool cover -html=coverage.out -o coverage.html

# Cleanup
clean:
	@rm -rf bin/
	@rm -f coverage.out coverage.html
	@rm -rf docs
