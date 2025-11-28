# reMarkable MCP Server Design

An MCP (Model Context Protocol) server for interacting with the reMarkable tablet cloud API.

## Overview

This MCP server provides programmatic access to the reMarkable cloud service, enabling AI assistants and other MCP clients to manage documents, folders, and files on reMarkable tablets.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                      MCP Client                             │
│              (Claude, IDE, etc.)                            │
└─────────────────────┬───────────────────────────────────────┘
                      │ MCP Protocol (stdio/SSE)
┌─────────────────────▼───────────────────────────────────────┐
│                 remarkable-mcp Server                        │
├─────────────────────────────────────────────────────────────┤
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────────┐  │
│  │   Tools     │  │  Resources  │  │      Prompts        │  │
│  ├─────────────┤  ├─────────────┤  ├─────────────────────┤  │
│  │ upload      │  │ documents   │  │ organize_library    │  │
│  │ download    │  │ folders     │  │ backup_documents    │  │
│  │ delete      │  │ tree        │  │ convert_and_upload  │  │
│  │ move        │  │ metadata    │  └─────────────────────┘  │
│  │ mkdir       │  └─────────────┘                           │
│  │ search      │                                            │
│  │ annotate    │                                            │
│  └─────────────┘                                            │
├─────────────────────────────────────────────────────────────┤
│                   ReMarkable API Client                      │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  Auth Manager  │  Storage API  │  Notification WS    │   │
│  └──────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
                      │
                      ▼
         ┌────────────────────────┐
         │  reMarkable Cloud API  │
         │  my.remarkable.com     │
         └────────────────────────┘
```

## API Endpoints Reference

### Authentication
| Endpoint | Method | Host | Description |
|----------|--------|------|-------------|
| `/token/json/2/device/new` | POST | my.remarkable.com | Register device, get device token |
| `/token/json/2/user/new` | POST | my.remarkable.com | Exchange device token for user token |

### Service Discovery
| Endpoint | Method | Host | Description |
|----------|--------|------|-------------|
| `/service/json/1/document-storage` | GET | service-manager-production-dot-remarkable-production.appspot.com | Get storage API host |
| `/service/json/1/notifications` | GET | service-manager-production-dot-remarkable-production.appspot.com | Get notifications host |

### Storage API
| Endpoint | Method | Description |
|----------|--------|-------------|
| `/document-storage/json/2/docs` | GET | List all documents/folders |
| `/document-storage/json/2/docs?doc={id}` | GET | Get single document metadata |
| `/document-storage/json/2/upload/request` | PUT | Request upload URL |
| `/document-storage/json/2/upload/update-status` | PUT | Confirm upload complete |
| `/document-storage/json/2/delete` | PUT | Delete document/folder |

### Notifications
| Endpoint | Protocol | Description |
|----------|----------|-------------|
| `/notifications/ws/json/1` | WebSocket | Real-time sync notifications |

## Document Structure

Documents and folders are stored as flat items with parent references:

```json
{
  "ID": "uuid-string",
  "Version": 4,
  "Message": "",
  "Success": true,
  "BlobURLGet": "https://...",
  "BlobURLGetExpires": "2024-01-01T00:00:00Z",
  "ModifiedClient": "2024-01-01T00:00:00Z",
  "Type": "DocumentType",
  "VissibleName": "My Document",
  "CurrentPage": 0,
  "Bookmarked": false,
  "Parent": "parent-folder-uuid"
}
```

### Type Values
- `DocumentType` - A document (notebook, PDF, ePub)
- `CollectionType` - A folder

### Special Parent Values
- `""` (empty string) - Root folder
- `"trash"` - Trash folder

## MCP Tools

### Authentication Tools

#### `remarkable_register`
Register a new device with a one-time code from my.remarkable.com.

**Parameters:**
- `code` (string, required): 8-character one-time registration code

**Returns:**
- Success message with device ID stored

---

#### `remarkable_status`
Check authentication and connection status.

**Parameters:** None

**Returns:**
- Authentication status, token expiry, storage host

---

### Document Management Tools

#### `remarkable_list`
List documents and folders.

**Parameters:**
- `path` (string, optional): Folder path (default: "/")
- `recursive` (boolean, optional): Include subdirectories (default: false)
- `include_trash` (boolean, optional): Include trashed items (default: false)

**Returns:**
- Array of document/folder metadata

---

#### `remarkable_search`
Search for documents by name.

**Parameters:**
- `query` (string, required): Search query (supports regex)
- `type` (string, optional): Filter by "document" or "folder"

**Returns:**
- Matching documents with full paths

---

#### `remarkable_get_metadata`
Get detailed metadata for a document or folder.

**Parameters:**
- `path` (string, required): Document/folder path or ID

**Returns:**
- Full metadata including version, modification time, page count

---

#### `remarkable_mkdir`
Create a new folder.

**Parameters:**
- `path` (string, required): Full path for new folder

**Returns:**
- Created folder metadata

---

#### `remarkable_move`
Move or rename a document/folder.

**Parameters:**
- `source` (string, required): Source path or ID
- `destination` (string, required): Destination path

**Returns:**
- Updated item metadata

---

#### `remarkable_delete`
Delete a document or folder (moves to trash).

**Parameters:**
- `path` (string, required): Path or ID to delete
- `permanent` (boolean, optional): Permanently delete (default: false)

**Returns:**
- Deletion confirmation

---

### File Transfer Tools

#### `remarkable_upload`
Upload a file to reMarkable.

**Parameters:**
- `local_path` (string, required): Local file path
- `remote_path` (string, optional): Destination path on reMarkable
- `name` (string, optional): Display name (defaults to filename)

**Supported Formats:**
- PDF (.pdf)
- ePub (.epub)
- ZIP (reMarkable archive format)

**Returns:**
- Uploaded document metadata

---

#### `remarkable_download`
Download a document from reMarkable.

**Parameters:**
- `path` (string, required): Document path or ID
- `local_path` (string, required): Local destination path
- `format` (string, optional): Output format ("pdf", "epub", "zip", "annotated-pdf")

**Returns:**
- Download path and size

---

#### `remarkable_export_annotated`
Export a document with handwritten annotations as PDF.

**Parameters:**
- `path` (string, required): Document path or ID
- `local_path` (string, required): Local destination path

**Returns:**
- Exported PDF path

---

### Sync Tools

#### `remarkable_sync`
Force a sync with the cloud.

**Parameters:** None

**Returns:**
- Sync status and any changes

---

#### `remarkable_watch`
Watch for document changes (notification subscription).

**Parameters:**
- `timeout` (number, optional): Watch duration in seconds (default: 60)

**Returns:**
- Stream of change events

---

## MCP Resources

### `remarkable://documents`
List of all documents.

**URI Template:** `remarkable://documents/{path?}`

**Returns:** JSON array of document metadata

---

### `remarkable://document/{id}`
Single document content and metadata.

**URI Template:** `remarkable://document/{id}`

**Returns:** Document metadata and download URL

---

### `remarkable://folders`
Folder hierarchy.

**URI Template:** `remarkable://folders/{path?}`

**Returns:** Folder tree structure

---

### `remarkable://tree`
Full document tree visualization.

**Returns:** ASCII tree or JSON hierarchy

---

## MCP Prompts

### `organize_library`
Suggest organization for the document library.

**Arguments:**
- `strategy` (string, optional): "by-date", "by-type", "by-project"

---

### `backup_documents`
Create a backup plan for all documents.

**Arguments:**
- `local_dir` (string, required): Backup destination

---

### `import_documents`
Batch import documents from a local directory.

**Arguments:**
- `source_dir` (string, required): Source directory
- `target_folder` (string, optional): reMarkable destination folder

---

## Configuration

### Environment Variables

```bash
# Authentication token storage (default: ~/.remarkable-mcp/tokens.json)
REMARKABLE_TOKEN_PATH=/path/to/tokens.json

# Enable debug logging
REMARKABLE_DEBUG=1

# Custom API hosts (for rmfakecloud or testing)
REMARKABLE_AUTH_HOST=https://my.remarkable.com
REMARKABLE_STORAGE_HOST=https://storage.example.com

# Sync protocol version (1.5 = legacy, 3.0 = new)
REMARKABLE_SYNC_VERSION=1.5
```

### Token Storage

Tokens are stored in JSON format:

```json
{
  "device_token": "eyJ...",
  "device_id": "uuid",
  "device_desc": "desktop-linux",
  "user_token": "eyJ...",
  "user_token_expires": "2024-01-01T12:00:00Z",
  "storage_host": "https://storage.remarkable.com"
}
```

## Implementation Details

### Technology Stack

- **Language:** Python 3.11+
- **MCP SDK:** mcp (official Python SDK)
- **HTTP Client:** httpx (async support)
- **WebSocket:** websockets
- **File Handling:** zipfile, PyPDF2 (for annotations)

### Project Structure

```
remarkable-mcp/
├── pyproject.toml
├── README.md
├── DESIGN.md
├── src/
│   └── remarkable_mcp/
│       ├── __init__.py
│       ├── __main__.py          # Entry point
│       ├── server.py            # MCP server setup
│       ├── api/
│       │   ├── __init__.py
│       │   ├── auth.py          # Authentication handling
│       │   ├── client.py        # HTTP client wrapper
│       │   ├── storage.py       # Storage API operations
│       │   └── notifications.py # WebSocket notifications
│       ├── tools/
│       │   ├── __init__.py
│       │   ├── auth_tools.py
│       │   ├── document_tools.py
│       │   ├── transfer_tools.py
│       │   └── sync_tools.py
│       ├── resources/
│       │   ├── __init__.py
│       │   └── document_resources.py
│       ├── prompts/
│       │   ├── __init__.py
│       │   └── library_prompts.py
│       └── models/
│           ├── __init__.py
│           ├── document.py      # Document/Folder models
│           └── tree.py          # File tree utilities
└── tests/
    ├── conftest.py
    ├── test_auth.py
    ├── test_storage.py
    ├── test_tools.py
    └── fixtures/
        └── mock_responses.json
```

### Authentication Flow

```python
async def register_device(code: str) -> DeviceToken:
    """
    1. POST to /token/json/2/device/new with:
       - code: 8-char one-time code
       - deviceDesc: "desktop-linux" or similar
       - deviceID: generated UUID
    2. Store returned device token
    3. Immediately request user token
    """

async def get_user_token(device_token: str) -> UserToken:
    """
    1. POST to /token/json/2/user/new with device token
    2. Returns user token (expires in ~24h)
    3. Cache and auto-refresh as needed
    """
```

### Document ZIP Format

reMarkable documents are stored as ZIP archives:

```
{uuid}.zip
├── {uuid}.content          # JSON: page count, file type
├── {uuid}.metadata         # JSON: name, parent, version
├── {uuid}.pagedata         # Line-separated page template names
├── {uuid}/
│   ├── 0.rm                # Handwriting data (page 0)
│   ├── 1.rm                # Handwriting data (page 1)
│   ├── 0-metadata.json     # Page metadata
│   └── ...
└── {uuid}.pdf              # Original PDF (if uploaded)
```

### Error Handling

```python
class ReMarkableError(Exception):
    """Base exception for reMarkable API errors."""

class AuthenticationError(ReMarkableError):
    """Authentication failed or token expired."""

class DocumentNotFoundError(ReMarkableError):
    """Document or folder not found."""

class SyncConflictError(ReMarkableError):
    """Document version conflict during sync."""

class QuotaExceededError(ReMarkableError):
    """Cloud storage quota exceeded."""
```

## Security Considerations

1. **Token Storage**: Tokens stored with restricted file permissions (600)
2. **No Credential Logging**: Device codes and tokens never logged
3. **HTTPS Only**: All API communication over TLS
4. **Token Refresh**: User tokens auto-refreshed before expiry

## Future Enhancements

### Phase 2
- Template management (custom page templates)
- Handwriting recognition integration
- PDF annotation rendering
- Batch operations with progress

### Phase 3
- rmfakecloud compatibility
- Local-only mode (USB/SSH sync)
- Multi-device support
- Document sharing

## References

- [reMarkable Cloud API Documentation](https://akeil.de/posts/remarkable-cloud-api/)
- [splitbrain/ReMarkableAPI](https://github.com/splitbrain/ReMarkableAPI)
- [juruen/rmapi](https://github.com/juruen/rmapi)
- [MCP Specification](https://spec.modelcontextprotocol.io/)
