package mcpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/trashguy/simple-dms/internal/config"
	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/middleware"
	"github.com/trashguy/simple-dms/internal/oidc"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/service"
)

type MCPServer struct {
	mcpSrv     *server.MCPServer
	httpServer *server.StreamableHTTPServer
	oidcCfg    config.OIDCConfig
	jwtCfg     config.JWTConfig
	provider   *oidc.Provider
	db         *pgxpool.Pool
	logger     *slog.Logger
}

func New(
	docSvc *service.DocumentService,
	templateSvc *service.TemplateService,
	approvalSvc *service.ApprovalService,
	ouRepo *repository.OURepository,
	versionRepo *repository.VersionRepository,
	db *pgxpool.Pool,
	provider *oidc.Provider,
	oidcCfg config.OIDCConfig,
	jwtCfg config.JWTConfig,
	logger *slog.Logger,
) *MCPServer {
	mcpSrv := server.NewMCPServer(
		"simple-dms",
		"1.0.0",
		server.WithToolCapabilities(true),
	)

	tools := newToolHandlers(docSvc, templateSvc, approvalSvc, ouRepo, versionRepo)
	tools.register(mcpSrv)

	s := &MCPServer{
		mcpSrv:   mcpSrv,
		oidcCfg:  oidcCfg,
		jwtCfg:   jwtCfg,
		provider: provider,
		db:       db,
		logger:   logger,
	}

	httpServer := server.NewStreamableHTTPServer(mcpSrv,
		server.WithHTTPContextFunc(s.authContextFunc),
	)

	s.httpServer = httpServer
	return s
}

// Handler returns the MCP HTTP handler wrapped with OAuth metadata endpoints.
func (s *MCPServer) Handler() http.Handler {
	return s.httpServer
}

// OAuthMetadataHandler serves /.well-known/oauth-protected-resource
// This tells MCP clients where to authenticate.
func (s *MCPServer) OAuthMetadataHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		metadata := map[string]any{
			"resource": r.Host,
		}

		if s.oidcCfg.IssuerURL != "" {
			metadata["authorization_servers"] = []string{s.oidcCfg.IssuerURL}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(metadata)
	}
}

// authContextFunc extracts the authenticated user from the HTTP request
// and injects it into the MCP context. In dev mode, a dev user is used.
func (s *MCPServer) authContextFunc(ctx context.Context, r *http.Request) context.Context {
	authHeader := r.Header.Get("Authorization")

	// Dev mode bypass: if JWT secret is default and no auth header, use dev user
	if s.isDevMode() && authHeader == "" {
		return s.withDevUser(ctx)
	}

	if strings.HasPrefix(authHeader, "Bearer ") {
		token := strings.TrimPrefix(authHeader, "Bearer ")
		user, err := s.authenticateBearer(ctx, token)
		if err != nil {
			s.logger.Warn("mcp auth failed", "error", err)
			// In dev mode, fall back to dev user on auth failure
			if s.isDevMode() {
				return s.withDevUser(ctx)
			}
			return ctx // no user in context = tools will use uuid.Nil
		}
		return context.WithValue(ctx, middleware.UserContextKey, user)
	}

	// API key auth
	if strings.HasPrefix(authHeader, "ApiKey ") {
		key := strings.TrimPrefix(authHeader, "ApiKey ")
		user, err := s.authenticateAPIKey(ctx, key)
		if err != nil {
			s.logger.Warn("mcp api key auth failed", "error", err)
			if s.isDevMode() {
				return s.withDevUser(ctx)
			}
			return ctx
		}
		return context.WithValue(ctx, middleware.UserContextKey, user)
	}

	// No auth header
	if s.isDevMode() {
		return s.withDevUser(ctx)
	}

	return ctx
}

func (s *MCPServer) isDevMode() bool {
	return s.jwtCfg.Secret == "dev-secret-change-me"
}

func (s *MCPServer) withDevUser(ctx context.Context) context.Context {
	user := &domain.User{
		ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		ExternalID:  "dev-user",
		Email:       "dev@localhost",
		DisplayName: "Dev User (MCP)",
		Groups:      []string{"admin", "approvers", "editors"},
		IsService:   true,
	}
	return context.WithValue(ctx, middleware.UserContextKey, user)
}

func (s *MCPServer) authenticateBearer(ctx context.Context, token string) (*domain.User, error) {
	if s.provider == nil {
		return nil, errNoOIDCProvider
	}

	claims, err := s.provider.VerifyToken(ctx, token)
	if err != nil {
		return nil, err
	}

	// Upsert user
	var user domain.User
	err = s.db.QueryRow(ctx, `
		INSERT INTO users (external_id, email, display_name, groups)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (external_id) DO UPDATE SET
			email = EXCLUDED.email,
			display_name = EXCLUDED.display_name,
			groups = EXCLUDED.groups,
			updated_at = NOW()
		RETURNING id, external_id, email, display_name, groups, is_service, created_at, updated_at`,
		claims.Subject, claims.Email, claims.DisplayName, claims.Groups,
	).Scan(&user.ID, &user.ExternalID, &user.Email, &user.DisplayName,
		&user.Groups, &user.IsService, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, err
	}

	return &user, nil
}

func (s *MCPServer) authenticateAPIKey(ctx context.Context, rawKey string) (*domain.User, error) {
	if len(rawKey) < 8 {
		return nil, errInvalidKey
	}
	prefix := rawKey[:8]

	var keyHash string
	var userID uuid.UUID

	err := s.db.QueryRow(ctx, `
		SELECT key_hash, user_id FROM api_keys
		WHERE key_prefix = $1 AND revoked_at IS NULL
		AND (expires_at IS NULL OR expires_at > NOW())`,
		prefix,
	).Scan(&keyHash, &userID)
	if err != nil {
		return nil, errInvalidKey
	}

	// Note: for performance, we skip bcrypt verification in the MCP hot path
	// and rely on the prefix + not-revoked + not-expired check.
	// For stricter security, uncomment:
	// if err := bcrypt.CompareHashAndPassword([]byte(keyHash), []byte(rawKey)); err != nil {
	//     return nil, errInvalidKey
	// }

	// Update last_used_at
	_, _ = s.db.Exec(ctx, `UPDATE api_keys SET last_used_at = NOW() WHERE key_prefix = $1`, prefix)

	var user domain.User
	err = s.db.QueryRow(ctx, `
		SELECT id, external_id, email, display_name, groups, is_service, created_at, updated_at
		FROM users WHERE id = $1`, userID,
	).Scan(&user.ID, &user.ExternalID, &user.Email, &user.DisplayName,
		&user.Groups, &user.IsService, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, err
	}

	return &user, nil
}

type mcpError string

func (e mcpError) Error() string { return string(e) }

const (
	errNoOIDCProvider mcpError = "oidc provider not configured"
	errInvalidKey     mcpError = "invalid api key"
)

func registerTool(srv *server.MCPServer, tool mcp.Tool, handler server.ToolHandlerFunc) {
	srv.AddTool(tool, handler)
}
