# remarkable development commands

# Default: show available recipes
default:
    @just --list

# Build the binary
build:
    go build -o bin/remarkable ./cmd/remarkable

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
    go run ./cmd/remarkable auth

# Check authentication status
auth-status:
    @go run ./cmd/remarkable auth status || true

# Revoke authentication tokens
auth-revoke:
    go run ./cmd/remarkable auth revoke

# --- Server ---

# Run MCP server over stdio
mcp:
    go run ./cmd/remarkable mcp stdio

# --- Development helpers ---

# Show help
help:
    go run ./cmd/remarkable help

# Show version
version:
    go run ./cmd/remarkable version

# Watch and rebuild on changes (requires watchexec)
watch:
    watchexec -e go -r -- go build ./...

# Install binary to GOPATH/bin
install:
    go install ./cmd/remarkable

# Show token file location
token-path:
    @echo "$HOME/.local/state/remarkable-mcp/tokens.json"

# Show token file contents (if exists)
token-show:
    @cat "$HOME/.local/state/remarkable-mcp/tokens.json" 2>/dev/null || echo "No token file found"
