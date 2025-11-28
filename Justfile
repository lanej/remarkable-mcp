# remarkable-mcp development commands

# Default: show available recipes
default:
    @just --list

# Build the binary
build:
    go build -o bin/remarkable-mcp ./cmd/remarkable-mcp

# Run tests
test:
    go test ./...

# Run tests with verbose output
test-v:
    go test -v ./...

# Run tests with coverage
test-cover:
    go test ./... -cover

# Run acceptance tests (requires authentication)
test-acceptance:
    go test -tags=acceptance -v ./...

# Run acceptance tests with short output
test-acceptance-short:
    go test -tags=acceptance ./...

# Check code compiles without building
check:
    go build ./...

# Run go vet
vet:
    go vet ./...

# Format code
fmt:
    go fmt ./...

# Run all checks (fmt, vet, test)
ci: fmt vet test

# Generate API code from OpenAPI spec
generate:
    go generate ./...

# Clean build artifacts
clean:
    rm -rf bin/
    go clean

# --- Authentication ---

# Authenticate with reMarkable cloud (interactive)
auth:
    go run ./cmd/remarkable-mcp auth

# Check authentication status
auth-status:
    @go run ./cmd/remarkable-mcp auth status || true

# Revoke authentication tokens
auth-revoke:
    go run ./cmd/remarkable-mcp auth revoke

# --- Server ---

# Run MCP server
serve:
    go run ./cmd/remarkable-mcp serve

# Run MCP server with custom token limit
serve-limit limit="8000":
    go run ./cmd/remarkable-mcp serve -max-response-tokens {{limit}}

# --- Development helpers ---

# Show help
help:
    go run ./cmd/remarkable-mcp help

# Show version
version:
    go run ./cmd/remarkable-mcp version

# Test MCP server with JSON-RPC (list tools)
test-rpc:
    @printf '%s\n%s\n%s\n' \
        '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}' \
        '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
        '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' \
        | go run ./cmd/remarkable-mcp 2>/dev/null

# Watch and rebuild on changes (requires watchexec)
watch:
    watchexec -e go -r -- go build ./...

# Install binary to GOPATH/bin
install:
    go install ./cmd/remarkable-mcp

# Show token file location
token-path:
    @echo "$HOME/.local/state/remarkable-mcp/tokens.json"

# Show token file contents (if exists)
token-show:
    @cat "$HOME/.local/state/remarkable-mcp/tokens.json" 2>/dev/null || echo "No token file found"
