# REST API Reference

The Simple DMS REST API is served at `/api/v1/`. Interactive documentation is available at `/swagger/` when the server is running.

## Authentication

All `/api/v1/*` endpoints require authentication. Unauthenticated requests receive `401 Unauthorized`.

Supported methods:
- **Bearer Token** - `Authorization: Bearer <jwt>` (obtained via OIDC login flow)
- **API Key** - `Authorization: ApiKey sdms_<key>` (created via admin API)
- **Dev Mode** - When `SIMPLEDMS_JWT_SECRET` is the default, requests without auth headers are auto-authenticated as an admin dev user

## Authorization

The system uses **default-deny** RBAC:
- Users must have explicit role mappings (via OIDC groups) to access resources
- Roles are scoped to organizational units
- Document visibility (private/restricted/internal) controls read access
- Write operations require at least `editor` role in the document's OU

## Endpoints

### Health

| Method | Path | Description |
|--------|------|-------------|
| GET | `/healthz` | Liveness probe (port 9090) |
| GET | `/readyz` | Readiness probe - checks DB + S3 (port 9090) |

### Authentication

| Method | Path | Description |
|--------|------|-------------|
| GET | `/auth/login` | Redirect to OIDC provider |
| GET | `/auth/callback` | OIDC callback, creates session |
| GET | `/auth/me` | Get current user info |

### Documents

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/documents` | Create a new document (draft) |
| GET | `/api/v1/documents` | List documents (filterable) |
| GET | `/api/v1/documents/{id}` | Get document metadata |
| GET | `/api/v1/documents/{id}/content` | Get document markdown content |
| PUT | `/api/v1/documents/{id}/content` | Update content (creates new version) |
| DELETE | `/api/v1/documents/{id}` | Soft-delete document |

**Query Parameters for GET /api/v1/documents:**

| Param | Type | Description |
|-------|------|-------------|
| `q` | string | Search by title (ILIKE) |
| `ou_id` | uuid | Filter by organizational unit |
| `type` | string | Filter by type: sop, runbook, dr, policy |
| `status` | string | Filter by status: draft, in_review, approved, superseded, archived |
| `page` | int | Page number (default: 1) |
| `per_page` | int | Items per page (default: 20) |

### Versions

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v1/documents/{id}/versions` | List all versions of a document |
| GET | `/api/v1/documents/{id}/versions/{num}/content` | Get specific version content |

### Approval Workflow

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/documents/{id}/submit-for-review` | Submit draft for review |
| GET | `/api/v1/documents/{id}/approval` | Get current approval status + votes |
| POST | `/api/v1/documents/{id}/approve` | Approve (with optional comment) |
| POST | `/api/v1/documents/{id}/reject` | Reject (with comment) |
| POST | `/api/v1/documents/{id}/cancel-review` | Cancel review (author only) |
| GET | `/api/v1/documents/{id}/diff?from=N&to=M` | Diff between two versions |
| GET | `/api/v1/approvals/pending` | List pending approvals for current user |

### Organizational Units

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/ous` | Create OU |
| GET | `/api/v1/ous` | List all OUs |
| GET | `/api/v1/ous/{id}` | Get OU details |
| PUT | `/api/v1/ous/{id}` | Update OU |
| DELETE | `/api/v1/ous/{id}` | Delete OU (no children/documents) |
| GET | `/api/v1/ous/{id}/children` | List child OUs |

### Templates

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/templates` | Create template |
| GET | `/api/v1/templates` | List templates (?type=sop) |
| GET | `/api/v1/templates/{id}` | Get template metadata |
| GET | `/api/v1/templates/{id}/content` | Get template content |
| PUT | `/api/v1/templates/{id}` | Update template |
| DELETE | `/api/v1/templates/{id}` | Delete template |

### Approval Rules

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/approval-rules` | Create approval rule |
| GET | `/api/v1/approval-rules` | List rules (?ou_id=...&type=...) |
| PUT | `/api/v1/approval-rules/{id}` | Update rule |
| DELETE | `/api/v1/approval-rules/{id}` | Delete rule |

### API Keys

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/api-keys` | Create API key |
| GET | `/api/v1/api-keys` | List API keys |
| DELETE | `/api/v1/api-keys/{id}` | Revoke API key |

## Request/Response Examples

### Create a Document

```bash
curl -X POST http://localhost:8080/api/v1/documents \
  -H "Authorization: ApiKey sdms_..." \
  -H "Content-Type: application/json" \
  -d '{
    "title": "Database Backup Procedure",
    "type": "sop",
    "ou_id": "550e8400-e29b-41d4-a716-446655440000",
    "visibility": "private",
    "content": "# Database Backup Procedure\n\n## Purpose\n..."
  }'
```

Visibility options: `private` (default), `restricted`, `internal`.

Response (201):
```json
{
  "id": "770e8400-e29b-41d4-a716-446655440000",
  "document_number": "SOP-ENG-001",
  "title": "Database Backup Procedure",
  "type": "sop",
  "status": "draft",
  "visibility": "private",
  "current_version": 1,
  "created_at": "2026-03-26T14:00:00Z"
}
```

### Get Document Content

```bash
curl http://localhost:8080/api/v1/documents/770e8400-.../content \
  -H "Authorization: ApiKey sdms_..."
```

Response (200):
```json
{
  "content": "# Database Backup Procedure\n\n## Purpose\n..."
}
```

### Get Diff Between Versions

```bash
curl "http://localhost:8080/api/v1/documents/770e8400-.../diff?from=1&to=2" \
  -H "Authorization: ApiKey sdms_..."
```

Response (200):
```json
{
  "document_id": "770e8400-...",
  "from_version": 1,
  "to_version": 2,
  "diff": {
    "hunks": [
      {
        "old_start": 15,
        "new_start": 15,
        "lines": [
          {"op": "equal", "content": "## Step 3: Verify Backup"},
          {"op": "delete", "content": "Run pg_verify on the dump file."},
          {"op": "insert", "content": "Run pg_verify --checksum on the dump file."},
          {"op": "insert", "content": "Ensure checksum matches the recorded value."}
        ]
      }
    ],
    "additions": 2,
    "deletions": 1
  }
}
```

## Error Responses

All errors return JSON:

```json
{
  "error": "description of the error"
}
```

Common status codes:
- `400` - Bad request (invalid parameters)
- `401` - Unauthorized (missing or invalid auth)
- `403` - Forbidden (insufficient role/permissions)
- `404` - Resource not found
- `409` - Conflict (e.g., deleting OU with children)
- `500` - Internal server error
