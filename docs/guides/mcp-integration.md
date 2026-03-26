# MCP Integration Guide

Simple DMS exposes a [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) server that allows Claude and other AI models to interact with the document management system programmatically.

## Overview

The MCP server is embedded in the main application binary and served via Streamable HTTP transport at `/mcp`. It provides 9 tools covering the full document authoring workflow.

## Configuration

The MCP server is enabled by default. Configuration via environment variables:

```
SIMPLEDMS_MCP_ENABLED=true    # Enable/disable MCP server
SIMPLEDMS_MCP_PATH=/mcp       # URL path for the MCP endpoint
```

## Authentication

The MCP server supports three authentication methods:

### OAuth 2.1 (Production)

The MCP server implements the MCP OAuth spec (2025-03-26). It serves `/.well-known/oauth-protected-resource` metadata pointing to your configured OIDC provider. MCP clients (like Claude) handle the OAuth dance automatically:

1. Client discovers the OIDC provider via `/.well-known/oauth-protected-resource`
2. Client runs the OAuth 2.1 flow with your OIDC provider
3. Client sends `Authorization: Bearer <token>` on all MCP requests
4. Server validates the token and runs tool calls as the authenticated user

### API Key

Pass an API key in the Authorization header. Useful for CI/CD or server-to-server integrations:

```
Authorization: ApiKey sdms_k8f2...
```

### Dev Mode (Local Development)

When `SIMPLEDMS_JWT_SECRET` is the default value (`dev-secret-change-me`), the MCP server automatically creates a dev user with admin/approver/editor access for all unauthenticated requests. No configuration needed for local development.

## Connecting Claude

### Claude Code (CLI) - Local Dev

```json
{
  "mcpServers": {
    "simple-dms": {
      "type": "streamable-http",
      "url": "http://localhost:8080/mcp"
    }
  }
}
```

### Claude Code (CLI) - Production with API Key

```json
{
  "mcpServers": {
    "simple-dms": {
      "type": "streamable-http",
      "url": "https://dms.your-company.com/mcp",
      "headers": {
        "Authorization": "ApiKey sdms_your-key-here"
      }
    }
  }
}
```

### Claude Desktop - Production with OAuth

```json
{
  "mcpServers": {
    "simple-dms": {
      "type": "streamable-http",
      "url": "https://dms.your-company.com/mcp"
    }
  }
}
```

Claude Desktop will automatically discover the OIDC provider and prompt you to authenticate via your browser.

## Available Tools

### list_documents

Search and list documents in the DMS.

**Parameters:**
| Name | Required | Description |
|------|----------|-------------|
| `ou_id` | No | Filter by organizational unit UUID |
| `type` | No | Filter by type: `sop`, `runbook`, `dr`, `policy` |
| `status` | No | Filter by status: `draft`, `in_review`, `approved`, `superseded`, `archived` |
| `query` | No | Search query for document title |

**Returns:** Array of document metadata (ID, document number, title, type, status, version, dates).

**Example prompt:** "List all draft SOPs"

### get_document

Get a document's full markdown content and metadata.

**Parameters:**
| Name | Required | Description |
|------|----------|-------------|
| `document_id` | Yes | Document UUID |
| `version` | No | Specific version number (defaults to latest) |

**Returns:** Document metadata plus full markdown content.

**Example prompt:** "Show me the content of document SOP-ENG-001"

### create_document

Create a new draft document.

**Parameters:**
| Name | Required | Description |
|------|----------|-------------|
| `title` | Yes | Document title |
| `type` | Yes | Document type: `sop`, `runbook`, `dr`, `policy` |
| `ou_id` | Yes | Organizational unit UUID |
| `content` | Yes | Document content in markdown |
| `ou_slug` | Yes | OU slug for document number generation |

**Returns:** Created document metadata with auto-generated document number.

**Example prompt:** "Create a new SOP for database backup procedures in the Engineering OU"

### update_document

Update a document's content, creating a new version.

**Parameters:**
| Name | Required | Description |
|------|----------|-------------|
| `document_id` | Yes | Document UUID |
| `content` | Yes | New markdown content |
| `change_note` | Yes | Description of what changed |

**Returns:** New version metadata (version number, content hash, S3 key).

**Example prompt:** "Update this SOP to add a step for verifying the backup checksum"

### get_diff

Get a line-level diff between two versions of a document.

**Parameters:**
| Name | Required | Description |
|------|----------|-------------|
| `document_id` | Yes | Document UUID |
| `from_version` | Yes | Source version number |
| `to_version` | Yes | Target version number |

**Returns:** Structured diff with hunks, line-level changes (insert/delete/equal), and statistics (additions/deletions).

**Example prompt:** "Show me what changed between version 1 and version 3 of this document"

### get_template

Get the default template content for a document type.

**Parameters:**
| Name | Required | Description |
|------|----------|-------------|
| `type` | Yes | Document type: `sop`, `runbook`, `dr`, `policy` |

**Returns:** Template markdown content.

**Example prompt:** "Get the SOP template so I can write a new procedure"

### submit_for_review

Submit a draft document for approval review.

**Parameters:**
| Name | Required | Description |
|------|----------|-------------|
| `document_id` | Yes | Document UUID |

**Returns:** Approval request details (ID, status, version number).

**Example prompt:** "Submit this SOP for review"

### list_ous

List all organizational units.

**Parameters:** None

**Returns:** Array of OUs with ID, name, slug, path, and depth.

**Example prompt:** "What organizational units are available?"

### get_approval_status

Check the approval status of a document.

**Parameters:**
| Name | Required | Description |
|------|----------|-------------|
| `document_id` | Yes | Document UUID |

**Returns:** Active approval request with status, votes, and diff baseline version.

**Example prompt:** "Has the database backup SOP been approved yet?"

## Typical AI Workflow

Here's how Claude would typically author a document:

### 1. Discover the Organization

```
Claude: "Let me check what OUs are available."
Tool call: list_ous
Result: [Engineering (eng), Operations (ops), Security (sec)]
```

### 2. Get the Template

```
Claude: "I'll get the SOP template to follow the correct format."
Tool call: get_template { type: "sop" }
Result: "# [Title]\n\n## Purpose\n..."
```

### 3. Create the Document

```
Claude: "Now I'll create the SOP using the template structure."
Tool call: create_document {
  title: "Database Backup Procedure",
  type: "sop",
  ou_id: "...",
  ou_slug: "eng",
  content: "# Database Backup Procedure\n\n## Purpose\n..."
}
Result: { document_number: "SOP-ENG-001", id: "..." }
```

### 4. Iterate on the Draft

```
Claude: "Let me add the verification steps."
Tool call: update_document {
  document_id: "...",
  content: "...(updated content)...",
  change_note: "Added backup verification and checksum validation steps"
}
Result: { version_number: 2 }
```

### 5. Review Changes

```
Claude: "Let me verify what changed between versions."
Tool call: get_diff { document_id: "...", from_version: "1", to_version: "2" }
Result: { additions: 12, deletions: 2, hunks: [...] }
```

### 6. Submit for Review

```
Claude: "The document looks good. Submitting for review."
Tool call: submit_for_review { document_id: "..." }
Result: { status: "pending", version_number: 2 }
```

### 7. Check Status Later

```
Claude: "Let me check if it's been approved."
Tool call: get_approval_status { document_id: "..." }
Result: { status: "approved", votes: [...] }
```

## Access Control

MCP tool calls respect the same access control model as the UI and API:

- **Default deny**: The authenticated MCP user must have role mappings to access documents
- **OU-scoped roles**: The user's OIDC groups determine their role per OU
- **Document visibility**: MCP tools only return documents the user can see (private, restricted, or internal)
- **Write access**: Creating/updating documents requires `editor` role or above in the target OU
- **Approve/reject**: Intentionally excluded from MCP tools - these should remain human decisions
- **Audit trail**: All document mutations create versioned records (content is never overwritten)

## Security Notes

- In dev mode, all MCP requests run as an admin dev user (no auth required)
- In production, configure OIDC or use API keys for MCP authentication
- The MCP server serves `/.well-known/oauth-protected-resource` for OAuth discovery
- Tool calls run as the authenticated user, not a system account
