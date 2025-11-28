# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build and Development Commands

Use `just` for all common tasks:

```bash
just build              # Build binary to bin/remarkable-mcp
just test               # Run unit tests
just test-v             # Run tests with verbose output
just test-cover         # Run tests with coverage
just test-acceptance    # Run acceptance tests (requires authentication)
just check              # Verify code compiles
just vet                # Run go vet
just fmt                # Format code
just ci                 # Run fmt, vet, test
just generate           # Regenerate API code from OpenAPI spec
```

Authentication and server:
```bash
just auth               # Interactive authentication with reMarkable cloud
just auth-status        # Check authentication status
just serve              # Run MCP server
just test-rpc           # Test MCP server with JSON-RPC
```

Run a single test:
```bash
go test -v -run TestFunctionName ./internal/remarkable/...
```

## Architecture Overview

This is an MCP (Model Context Protocol) server that provides Claude access to the reMarkable tablet cloud API.

### Key Components

**`cmd/remarkable-mcp/main.go`** - CLI entry point with subcommands:
- `auth` - Interactive device registration flow
- `serve` - Runs the MCP server (default when invoked by MCP clients)

**`internal/remarkable/client.go`** - reMarkable cloud API client using sync v3 protocol:
- Authentication via `webapp-prod.cloud.remarkable.engineering`
- Document listing via `internal.cloud.remarkable.com/sync/v3/`
- Token persistence in `~/.local/state/remarkable-mcp/tokens.json` (XDG spec)

**`internal/server/server.go`** - MCP server implementation:
- Registers tools (remarkable_list, remarkable_search, remarkable_tree, etc.)
- Uses `github.com/modelcontextprotocol/go-sdk/mcp` for MCP protocol
- Token-aware response limiting for large libraries

**`internal/api/`** - Generated API client from OpenAPI spec:
- Do NOT edit `oas_*_gen.go` files directly
- Regenerate with `just generate` after modifying `api/openapi.yaml`
- Uses ogen for type-safe API clients

### Sync Protocol

The reMarkable API uses sync v3 (sync15 protocol):
1. Get root hash from `/sync/v3/root`
2. Fetch file index by hash
3. For each document, fetch blob index then `.metadata` file

This is slower than the deprecated document-storage API but is the only working option.

### Acceptance Tests

Acceptance tests require prior authentication and run against the real API:
```bash
just auth               # Must authenticate first
just test-acceptance    # Tests are read-only, avoid modifying user data
```

Tests use build tag `//go:build acceptance` and skip if not authenticated.
