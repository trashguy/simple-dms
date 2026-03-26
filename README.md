# Simple DMS

A Document Management System built in Go for managing QMS documents (SOPs, runbooks, DR plans, policies) with version control, approval workflows, and AI integration.

## Features

- **Document Management** - Create, edit, and version markdown documents following QMS templates
- **Approval Workflows** - Configurable multi-approver review process with diff generation
- **Organizational Units** - Hierarchical OU tree for organizing documents by department/team
- **OIDC Authentication** - Generic OpenID Connect (works with Keycloak, Okta, Azure AD, Google)
- **Default-Deny RBAC** - OU-scoped roles (Viewer, Editor, Approver, Admin) mapped from OIDC groups
- **Document Visibility** - Private (OU-only), Restricted (OU + listed groups), Internal (all users)
- **API Key Auth** - Service account keys for AI/automation integration
- **MCP OAuth** - OAuth 2.1 support for MCP clients, with dev mode bypass
- **Web UI** - Server-rendered UI with HTMX, Tailwind CSS, dark mode
- **MCP Server** - Model Context Protocol server for Claude/AI document authoring
- **REST API** - Full JSON API with OpenAPI/Swagger documentation
- **S3 Storage** - Any S3-compatible backend (AWS S3, MinIO, R2, etc.)
- **Kubernetes Ready** - Distroless Docker image, health probes, Kustomize manifests

## Quick Start

### Prerequisites

- Docker and Docker Compose
- Go 1.25+ (for local development)

### Run Locally

```bash
# Start PostgreSQL, MinIO, run migrations, and launch the app
make compose-up

# Access the UI
open http://localhost:8081

# Access the API
curl http://localhost:8081/api/v1/

# Access Swagger docs
open http://localhost:8081/swagger/

# View logs
make compose-logs

# Stop everything
make compose-down
```

### Local Development (without Docker)

```bash
# Start just the infrastructure
docker compose up -d postgres minio minio-setup
docker compose run --rm migrate

# Run the app locally
export SIMPLEDMS_DB_HOST=localhost SIMPLEDMS_DB_PASSWORD=localdev SIMPLEDMS_S3_ENDPOINT=http://localhost:9000
make run
```

## Architecture

```
Single Go binary serving:
  :8080  Web UI (/) + REST API (/api/v1/) + MCP Server (/mcp) + Swagger (/swagger/)
  :9090  Health probes (/healthz, /readyz) + Metrics
```

**Stack:** Go, PostgreSQL, S3-compatible storage, HTMX + Tailwind CSS

**Layering:** Handler (HTTP) -> Service (business logic) -> Repository (PostgreSQL) + Storage (S3)

## Project Structure

```
cmd/server/          Entry point, wiring, graceful shutdown
internal/
  config/            Environment-based configuration (SIMPLEDMS_* prefix)
  domain/            Domain types (Document, Version, OU, Approval, User, etc.)
  handler/           REST API handlers (chi router)
  middleware/        Auth (OIDC + API key), RBAC, logging, request ID
  service/           Business logic (document, approval, template, diff)
  repository/        PostgreSQL data access (pgx, raw SQL)
  storage/           S3-compatible object storage
  oidc/              Generic OIDC provider wrapper
  mcpserver/         MCP protocol server (9 tools)
  ui/                Web UI handlers, template engine, markdown rendering
web/
  templates/         Go html/template files (layouts, pages, fragments)
  static/            CSS and JS assets
migrations/          PostgreSQL schema migrations
deploy/
  docker/            Multi-stage Dockerfile (distroless)
  k8s/base/          Kustomize manifests
docs/
  guides/            Workflow documentation
  swagger.*          Auto-generated OpenAPI spec
```

## Document Lifecycle

```
Draft  -->  In Review  -->  Approved  -->  Superseded (when new version approved)
  ^             |                               |
  |          Rejected                       Archived (manual)
  +-------------+
```

## Access Control

**Default deny** - no access without explicit role mapping.

| Concept | Description |
|---------|-------------|
| **Roles** | `viewer` < `editor` < `approver` < `admin` (hierarchical) |
| **OU Scoping** | Roles are granted per OU via OIDC group mappings |
| **Visibility** | Documents can be `private` (OU-only), `restricted` (OU + listed groups), or `internal` (all authenticated users) |
| **Dev Mode** | When `SIMPLEDMS_JWT_SECRET` is default, all interfaces auto-create an admin dev user |

## Configuration

All configuration via environment variables with `SIMPLEDMS_` prefix. See [.env.example](.env.example) for the full list.

Key variables:
| Variable | Description | Default |
|----------|-------------|---------|
| `SIMPLEDMS_SERVER_PORT` | HTTP port | `8080` |
| `SIMPLEDMS_DB_HOST` | PostgreSQL host | `localhost` |
| `SIMPLEDMS_S3_ENDPOINT` | S3 endpoint URL | `http://localhost:9000` |
| `SIMPLEDMS_OIDC_ISSUER_URL` | OIDC provider URL | - |
| `SIMPLEDMS_MCP_ENABLED` | Enable MCP server | `true` |

## Make Targets

```
make build          Build the Go binary
make run            Build and run locally
make test           Run tests with coverage
make lint           Run golangci-lint
make swagger        Regenerate OpenAPI spec
make compose-up     Start local dev environment
make compose-down   Stop local dev environment
make docker-build   Build Docker image
make migrate-up     Run database migrations
make migrate-create Create new migration (NAME=description)
```

## Documentation

- [UI Workflows](docs/guides/ui-workflows.md) - How to use the web interface
- [MCP Integration](docs/guides/mcp-integration.md) - AI/Claude document authoring via MCP
- [API Reference](docs/guides/api-reference.md) - REST API overview
- [Administration](docs/guides/administration.md) - Setup, auth, and admin tasks
- [Swagger UI](/swagger/) - Interactive API documentation (when running)

## License

Proprietary
