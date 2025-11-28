# remarkable-mcp

An MCP (Model Context Protocol) server for the reMarkable tablet cloud API, written in Go.

## Features

- **Document Management**: List, search, move, and delete documents
- **Folder Operations**: Create and manage folder hierarchies
- **File Transfer**: Upload PDFs/ePubs and download documents
- **Tree View**: Visualize your entire document library
- **Authentication**: Secure device registration with reMarkable cloud

## Installation

```bash
# Clone the repository
git clone https://github.com/yourusername/remarkable-mcp.git
cd remarkable-mcp

# Build
go build -o remarkable-mcp ./cmd/remarkable-mcp

# Or install directly
go install ./cmd/remarkable-mcp
```

## Quick Start

### 1. Register Your Device

1. Go to [my.remarkable.com](https://my.remarkable.com)
2. Generate a one-time code
3. Register using the MCP tool:

```
remarkable_register with code: "your-8-char-code"
```

### 2. Configure Claude Desktop

Add to your Claude Desktop configuration (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS):

```json
{
  "mcpServers": {
    "remarkable": {
      "command": "/path/to/remarkable-mcp"
    }
  }
}
```

Or if using `go run`:

```json
{
  "mcpServers": {
    "remarkable": {
      "command": "go",
      "args": ["run", "./cmd/remarkable-mcp"],
      "cwd": "/path/to/remarkable-mcp"
    }
  }
}
```

### 3. Start Using

Ask Claude to:
- "Show me my reMarkable document tree"
- "Search for documents containing 'notes'"
- "Upload this PDF to my reMarkable"
- "Create a folder called 'Work Projects'"

## Available Tools

| Tool | Description |
|------|-------------|
| `remarkable_register` | Register device with one-time code |
| `remarkable_status` | Check authentication status |
| `remarkable_list` | List documents in a folder |
| `remarkable_search` | Search by name (regex) |
| `remarkable_tree` | Show full document tree |
| `remarkable_get` | Get item metadata |
| `remarkable_mkdir` | Create folder |
| `remarkable_move` | Move/rename item |
| `remarkable_delete` | Delete item |
| `remarkable_upload` | Upload PDF/ePub |
| `remarkable_download` | Download document |

## Resources

Access document data directly:

- `remarkable://documents` - All documents as JSON
- `remarkable://folders` - All folders as JSON
- `remarkable://tree` - ASCII tree view

## Prompts

Built-in workflows:

- `organize_library` - Get organization suggestions
- `backup_documents` - Create backup plan
- `import_documents` - Batch import files

## Development

```bash
# Run tests
go test ./...

# Run tests with coverage
go test -cover ./...

# Build
go build ./cmd/remarkable-mcp

# Run directly
go run ./cmd/remarkable-mcp
```

## Project Structure

```
remarkable-mcp/
├── cmd/remarkable-mcp/     # Entry point
│   └── main.go
├── internal/
│   ├── remarkable/         # reMarkable API client
│   │   ├── auth.go        # Authentication
│   │   ├── client.go      # High-level client
│   │   ├── storage.go     # Document operations
│   │   ├── tokens.go      # Token persistence
│   │   └── types.go       # Data models
│   └── server/            # MCP server
│       ├── server.go      # Tools
│       ├── resources.go   # Resources
│       └── prompts.go     # Prompts
├── go.mod
├── go.sum
├── README.md
└── DESIGN.md
```

## Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `REMARKABLE_TOKEN_PATH` | Token storage path | `~/.remarkable-mcp/tokens.json` |

## Security

- Tokens stored with restricted permissions (0600)
- All communication over HTTPS
- Device codes never logged

## References

- [reMarkable Cloud API Documentation](https://akeil.de/posts/remarkable-cloud-api/)
- [rmapi](https://github.com/juruen/rmapi) - Go CLI client
- [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) - Official Go SDK
- [MCP Specification](https://spec.modelcontextprotocol.io/)

## License

MIT
