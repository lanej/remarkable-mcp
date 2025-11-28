<!--
Sync Impact Report
==================
Version change: N/A → 1.0.0 (initial ratification)
Modified principles: N/A (initial creation)
Added sections: All (Core Principles ×5, Security Requirements, Development Workflow, Governance)
Removed sections: None
Templates requiring updates:
  - .specify/templates/plan-template.md: ✅ Compatible (Constitution Check section present)
  - .specify/templates/spec-template.md: ✅ Compatible (no principle-specific requirements)
  - .specify/templates/tasks-template.md: ✅ Compatible (test requirements align with Principle III)
Follow-up TODOs: None
-->

# remarkable-mcp Constitution

## Core Principles

### I. Security-First Token Handling

All authentication tokens and credentials MUST be handled with security as the primary concern.

- Token files MUST be stored with restricted permissions (0600)
- Device codes and tokens MUST never be logged or exposed in error messages
- All cloud communication MUST use HTTPS exclusively
- Token refresh logic MUST handle expiration gracefully without exposing sensitive data
- Token storage MUST follow XDG Base Directory Specification (see Principle V)

**Rationale**: The project bridges user authentication with reMarkable's cloud services. Credential leakage would compromise user data and trust.

### II. API Resilience and Protocol Compliance

The client MUST adapt to reMarkable API changes and maintain MCP protocol compliance.

- API endpoint changes MUST be detected and handled gracefully with clear error messages
- The sync v3 protocol (sync15) MUST be used as the primary sync mechanism
- MCP tools MUST return well-formed responses per MCP specification
- Response size limits MUST be respected to prevent context overflow
- Network failures MUST result in actionable error messages, not credential exposure

**Rationale**: reMarkable's API has evolved (document-storage deprecated, sync v3 required). The project must remain functional across API transitions while maintaining MCP compatibility.

### III. Test-Driven Quality Assurance (NON-NEGOTIABLE)

All functionality MUST be covered by appropriate tests.

- Unit tests MUST accompany new functions and bug fixes
- Acceptance tests MUST use the `//go:build acceptance` tag
- Acceptance tests MUST require prior authentication and skip gracefully if unavailable
- Acceptance tests MUST be read-only to avoid modifying user data
- All tests MUST pass via `just ci` before merging
- Red-Green-Refactor: Write failing test → implement → verify pass

**Rationale**: The sync v3 protocol involves complex multi-step API interactions. Tests prevent regressions and document expected behavior.

### IV. Generated Code Discipline

Generated code MUST remain strictly separated from hand-written code.

- Files matching `oas_*_gen.go` in `internal/api/` MUST NOT be manually edited
- OpenAPI spec changes MUST be made to `api/openapi.yaml`, then regenerated via `just generate`
- Regeneration MUST be verified with `just check` before committing
- Generated code MUST be committed alongside spec changes in the same PR

**Rationale**: The ogen-generated API client provides type safety and consistency. Manual edits create merge conflicts and drift from the specification.

### V. XDG Compliance for Local State

Local state and configuration MUST follow XDG Base Directory Specification.

- Token storage MUST default to `$XDG_STATE_HOME/remarkable-mcp/tokens.json`
- When `XDG_STATE_HOME` is unset, fall back to `~/.local/state/remarkable-mcp/`
- Environment variable overrides (`REMARKABLE_TOKEN_PATH`) MUST be supported
- Directory creation MUST use 0700 permissions; file creation MUST use 0600

**Rationale**: XDG compliance ensures predictable file locations across Linux/macOS systems and respects user configuration preferences.

## Security Requirements

Token and credential handling follows defense-in-depth:

1. **Storage**: Tokens persisted with 0600 permissions in XDG-compliant paths
2. **Transport**: All API calls use HTTPS; no HTTP fallback
3. **Logging**: Device codes, tokens, and auth headers MUST never appear in logs or error output
4. **Expiration**: User tokens auto-refresh; expired tokens trigger re-authentication flow
5. **Revocation**: `just auth-revoke` removes stored credentials completely

## Development Workflow

### Quality Gates

All changes MUST pass before merge:

1. `just fmt` - Code formatting
2. `just vet` - Static analysis
3. `just test` - Unit tests
4. `just check` - Compilation verification

### Acceptance Testing

Acceptance tests run against the live reMarkable API:

```bash
just auth              # Authenticate first (one-time setup)
just test-acceptance   # Run read-only acceptance tests
```

### Code Generation

When modifying API contracts:

```bash
# Edit api/openapi.yaml
just generate          # Regenerate internal/api/oas_*_gen.go
just check             # Verify compilation
just test              # Verify no regressions
```

## Governance

This constitution supersedes conflicting practices. All code reviews MUST verify compliance.

### Amendment Procedure

1. Propose changes via pull request modifying this file
2. Document rationale for principle changes
3. Update version per semantic versioning:
   - **MAJOR**: Principle removal or incompatible redefinition
   - **MINOR**: New principle added or material expansion
   - **PATCH**: Clarifications, wording, typo fixes
4. Update Last Amended date upon merge

### Compliance Verification

- CI pipeline (`just ci`) MUST pass for all changes
- Security-sensitive changes require explicit review of token handling
- Generated code changes require corresponding spec changes

**Version**: 1.0.0 | **Ratified**: 2025-11-28 | **Last Amended**: 2025-11-28
