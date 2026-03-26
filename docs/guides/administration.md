# Administration Guide

## Deployment

### Docker Compose (Development)

```bash
make compose-up      # Start everything
make compose-down    # Stop everything
make compose-reset   # Destroy volumes and rebuild
make compose-logs    # Tail app logs
```

Default ports (development):
- `8081` - Application (UI + API + MCP + Swagger)
- `9091` - Metrics and health probes
- `5432` - PostgreSQL
- `9000` - MinIO S3 API
- `9001` - MinIO Console

### Kubernetes

Kustomize manifests are in `deploy/k8s/base/`:

```bash
kubectl apply -k deploy/k8s/base/
```

Before deploying, update the Secret manifest (`deploy/k8s/base/secret.yaml`) with real credentials:
- Database credentials and connection URL
- S3 access keys
- OIDC client ID and secret
- JWT signing secret

### Docker Image

```bash
make docker-build                    # Build image
make docker-push DOCKER_REPO=ghcr.io/your-org/simple-dms  # Push
```

The image uses `gcr.io/distroless/static-debian12:nonroot` as the base (no shell, minimal attack surface).

## Database

### Migrations

Migrations are in `migrations/` and run automatically in Docker Compose. For manual operation:

```bash
# Run pending migrations
make migrate-up

# Rollback last migration
make migrate-down

# Create a new migration
make migrate-create NAME=add_audit_log

# Force a specific version (recover from failed migration)
make migrate-force V=1
```

The migration tool (`golang-migrate`) is embedded in the Docker image. In Kubernetes, migrations run as a Job before the app deployment.

### Schema

The database has 12 tables:

| Table | Purpose |
|-------|---------|
| `ous` | Organizational unit hierarchy |
| `users` | User accounts (synced from OIDC) |
| `api_keys` | Service account API keys |
| `group_role_mappings` | OIDC group to DMS role mappings (OU-scoped or global) |
| `templates` | Document templates (optionally scoped to an OU) |
| `documents` | Document metadata (includes visibility: private/restricted/internal) |
| `document_versions` | Version records (pointer to S3 content) |
| `document_number_sequences` | Auto-increment counters per OU + type |
| `document_access_groups` | OIDC groups with read access to restricted documents |
| `approval_rules` | Who can approve what |
| `approval_requests` | Approval workflow state |
| `approval_votes` | Individual reviewer decisions |

## Authentication Setup

### OIDC Provider Configuration

Set these environment variables to connect to your OIDC provider:

```bash
SIMPLEDMS_OIDC_ISSUER_URL=https://auth.example.com/realms/simple-dms
SIMPLEDMS_OIDC_CLIENT_ID=simple-dms
SIMPLEDMS_OIDC_CLIENT_SECRET=your-client-secret
SIMPLEDMS_OIDC_REDIRECT_URL=https://dms.example.com/auth/callback
SIMPLEDMS_OIDC_GROUPS_CLAIM=groups    # The JWT claim containing group memberships
```

Your OIDC provider must:
1. Support OpenID Connect Discovery (`.well-known/openid-configuration`)
2. Return a `groups` claim (or custom claim configured via `OIDC_GROUPS_CLAIM`) in the ID token
3. Have the redirect URL registered as an allowed callback

### Provider-Specific Notes

**Keycloak:** Add a "groups" mapper to the client scope to include group memberships in the ID token.

**Azure AD / Entra:** Use `SIMPLEDMS_OIDC_GROUPS_CLAIM=groups`. Ensure the app registration has "Group claims" enabled under Token configuration.

**Okta:** Use `SIMPLEDMS_OIDC_GROUPS_CLAIM=groups`. Add the Groups claim to the authorization server.

**Google Workspace:** Google doesn't natively support a groups claim. Use Google Workspace Admin SDK or a middleware to inject groups.

### Development Mode

When `SIMPLEDMS_JWT_SECRET` is set to the default (`dev-secret-change-me`), all interfaces (UI, API, MCP) automatically create a dev user with admin access. No OIDC provider is needed for local development.

The dev mode bypass applies to:
- **Web UI** - Session auth middleware creates dev user
- **REST API** - Auth middleware creates dev user when no Authorization header present
- **MCP Server** - Auth context injects dev user for tool calls

## Role-Based Access Control

### Default Deny

The system uses a **default-deny** model. Users with no role mapping have **no access** - not even read access. The `viewer` role is the minimum explicit grant needed to see any private or restricted documents.

### Roles

| Role | Permissions |
|------|-------------|
| *(none)* | No access (default for unmapped users) |
| `viewer` | Read documents and templates within the OU |
| `editor` | Create and edit draft documents within the OU |
| `approver` | All editor permissions + approve/reject documents |
| `admin` | Full access including user management, API keys, rules |

Roles are hierarchical: admin > approver > editor > viewer > none.

### Group-to-Role Mapping

Map OIDC groups to DMS roles via the Admin UI (`/admin/role-mappings`) or API:

```bash
# Map the "engineering-editors" group to editor role for the Engineering OU
curl -X POST http://localhost:8080/api/v1/role-mappings \
  -H "Authorization: ApiKey sdms_..." \
  -d '{"group": "engineering-editors", "role": "editor", "ou_id": "..."}'

# Map "dms-admins" group to admin role globally (no OU scope)
curl -X POST http://localhost:8080/api/v1/role-mappings \
  -H "Authorization: ApiKey sdms_..." \
  -d '{"group": "dms-admins", "role": "admin"}'
```

### Scoping

- **Global mappings** (no `ou_id`): Apply to all organizational units
- **OU-scoped mappings**: Apply to a specific OU and its children (via path prefix matching)
- The highest-privilege role from all matching mappings is used
- **No mapping = no access** (default deny)

### Example Access Setup

```
Group: "all-employees"     -> Role: viewer  (global)     # Can see internal docs everywhere
Group: "engineering"       -> Role: editor  (OU: eng)    # Can create/edit in Engineering
Group: "eng-leads"         -> Role: approver (OU: eng)   # Can approve Engineering docs
Group: "hr-team"           -> Role: editor  (OU: hr)     # Can create/edit in HR
Group: "hr-managers"       -> Role: approver (OU: hr)    # Can approve HR docs
Group: "dms-admins"        -> Role: admin   (global)     # Full access everywhere
```

## Document Visibility

Documents have three visibility levels that control **read** access. Write/edit/approve permissions always require an OU-scoped role regardless of visibility.

### Visibility Levels

| Level | Who can read | Use case |
|-------|-------------|----------|
| `private` (default) | Only users with a role in the document's OU | HR internal policies, draft SOPs, sensitive procedures |
| `restricted` | Users with OU role + explicitly listed OIDC groups | Share with specific teams without giving them full OU access |
| `internal` | All authenticated DMS users | Employee handbooks, company-wide policies, onboarding docs |

### How Visibility Works

- **Private**: A document in the HR OU with `private` visibility is only visible to users who have a role mapping (viewer or above) for the HR OU.

- **Restricted**: A document in the HR OU with `restricted` visibility is visible to HR OU role holders plus any user whose OIDC groups match the document's access group list. For example, an onboarding guide might be restricted to the "new-hires" group.

- **Internal**: A document with `internal` visibility is readable by any authenticated user, regardless of their OU roles. They can view and read, but cannot edit, approve, or delete unless they have the appropriate OU role.

### Setting Visibility

Visibility is set when creating a document and can be changed by editors or admins in the document's OU.

### Access Groups (for Restricted Documents)

When a document's visibility is `restricted`, you can specify which OIDC groups should have read access beyond the OU role holders:

```bash
# Set access groups for a restricted document
curl -X PUT http://localhost:8080/api/v1/documents/{id}/access-groups \
  -H "Authorization: ApiKey sdms_..." \
  -d '{"groups": ["new-hires", "contractors"]}'
```

### Templates and Visibility

Templates can also be scoped to an OU. Templates with no OU are global and available to all. Templates with an OU are only available when creating documents in that OU.

## API Key Management

### Creating a Service Account

1. Go to **Admin > API Keys** in the UI
2. Enter a name (e.g., "claude-editor"), the user ID to act as, and scopes
3. Optionally set an expiry in days
4. Click **Create**
5. **Copy the key immediately** - it's only shown once

Or via API:

```bash
curl -X POST http://localhost:8080/api/v1/api-keys \
  -H "Authorization: ApiKey sdms_..." \
  -d '{
    "name": "claude-editor",
    "user_id": "00000000-0000-0000-0000-000000000001",
    "scopes": ["documents:read", "documents:write"],
    "expires_in_days": 90
  }'
```

### Key Format

API keys follow the format `sdms_<base64-encoded-random>`. The first 8 characters are stored as a prefix for lookup; the full key is bcrypt-hashed.

### Using API Keys

Pass the key in the Authorization header:

```bash
curl -H "Authorization: ApiKey sdms_k8f2..." http://localhost:8080/api/v1/documents
```

## Approval Rules

Configure approval requirements per OU and document type:

```bash
# Require 2 approvals from "sop-reviewers" group for SOPs in Engineering
curl -X POST http://localhost:8080/api/v1/approval-rules \
  -d '{
    "ou_id": "...",
    "document_type": "sop",
    "min_approvals": 2,
    "approver_group": "sop-reviewers"
  }'
```

If no rules match a document's OU + type, a default of 1 approval from any approver is used.

## S3 Storage

### Key Structure

```
documents/{document_id}/v{version_number}.md
templates/{template_id}/v{version}.md
```

Each version is an immutable S3 object. Content integrity is verified via SHA-256 hash stored in PostgreSQL.

### Compatible Backends

The application works with any S3-compatible storage:
- **AWS S3** - Set endpoint to default, disable path style
- **MinIO** - Enable `SIMPLEDMS_S3_USE_PATH_STYLE=true`
- **Cloudflare R2** - Set endpoint to your R2 URL
- **DigitalOcean Spaces** - Set endpoint to your Spaces URL

## Monitoring

### Health Probes

Health endpoints are on the metrics port (default 9090):

- `GET /healthz` - Liveness: returns 200 if process is running
- `GET /readyz` - Readiness: returns 200 if PostgreSQL and S3 are reachable

### Logging

Structured JSON logging via Go's `slog`. Configure level and format:

```bash
SIMPLEDMS_LOG_LEVEL=info       # debug, info, warn, error
SIMPLEDMS_LOG_FORMAT=json      # json or console
```

## OpenAPI / Swagger

Interactive API docs are served at `/swagger/`. To regenerate after API changes:

```bash
make swagger
```

This runs `swag init` to scan handler annotations and generate `docs/swagger.json`.
