package middleware

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/oidc"
)

type contextKeyType string

const (
	UserContextKey contextKeyType = "user"
	RoleContextKey contextKeyType = "role"
)

func UserFromContext(ctx context.Context) *domain.User {
	u, _ := ctx.Value(UserContextKey).(*domain.User)
	return u
}

func RoleFromContext(ctx context.Context) domain.Role {
	r, _ := ctx.Value(RoleContextKey).(domain.Role)
	return r
}

type AuthMiddleware struct {
	db        *pgxpool.Pool
	provider  *oidc.Provider
	logger    *slog.Logger
	jwtSecret string
}

func NewAuthMiddleware(db *pgxpool.Pool, provider *oidc.Provider, jwtSecret string, logger *slog.Logger) *AuthMiddleware {
	return &AuthMiddleware{db: db, provider: provider, jwtSecret: jwtSecret, logger: logger}
}

func (a *AuthMiddleware) isDevMode() bool {
	return a.jwtSecret == "dev-secret-change-me"
}

func (a *AuthMiddleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")

		var user *domain.User
		var err error

		switch {
		case strings.HasPrefix(authHeader, "Bearer "):
			token := strings.TrimPrefix(authHeader, "Bearer ")
			user, err = a.authenticateBearer(r.Context(), token)
		case strings.HasPrefix(authHeader, "ApiKey "):
			key := strings.TrimPrefix(authHeader, "ApiKey ")
			user, err = a.authenticateAPIKey(r.Context(), key)
		default:
			// Dev mode: create a dev user with admin access
			if a.isDevMode() {
				user = &domain.User{
					ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
					ExternalID:  "dev-user",
					Email:       "dev@localhost",
					DisplayName: "Dev User",
					Groups:      []string{"admin", "approvers", "editors"},
					IsService:   false,
				}
			} else {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing authorization header"})
				return
			}
		}

		if err != nil {
			a.logger.Warn("auth failed", "error", err)
			if a.isDevMode() {
				user = &domain.User{
					ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
					ExternalID:  "dev-user",
					Email:       "dev@localhost",
					DisplayName: "Dev User",
					Groups:      []string{"admin", "approvers", "editors"},
					IsService:   false,
				}
			} else {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
				return
			}
		}

		ctx := context.WithValue(r.Context(), UserContextKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *AuthMiddleware) authenticateBearer(ctx context.Context, token string) (*domain.User, error) {
	claims, err := a.provider.VerifyToken(ctx, token)
	if err != nil {
		return nil, err
	}

	// Upsert user
	user := &domain.User{
		ExternalID:  claims.Subject,
		Email:       claims.Email,
		DisplayName: claims.DisplayName,
		Groups:      claims.Groups,
	}

	err = a.db.QueryRow(ctx, `
		INSERT INTO users (external_id, email, display_name, groups)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (external_id) DO UPDATE SET
			email = EXCLUDED.email,
			display_name = EXCLUDED.display_name,
			groups = EXCLUDED.groups,
			updated_at = NOW()
		RETURNING id, created_at, updated_at`,
		user.ExternalID, user.Email, user.DisplayName, user.Groups,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)

	return user, err
}

func (a *AuthMiddleware) authenticateAPIKey(ctx context.Context, rawKey string) (*domain.User, error) {
	if len(rawKey) < 8 {
		return nil, ErrInvalidKey
	}
	prefix := rawKey[:8]

	var keyHash string
	var userID uuid.UUID
	var expiresAt *time.Time
	var revokedAt *time.Time

	err := a.db.QueryRow(ctx, `
		SELECT ak.key_hash, ak.user_id, ak.expires_at, ak.revoked_at
		FROM api_keys ak
		WHERE ak.key_prefix = $1`, prefix,
	).Scan(&keyHash, &userID, &expiresAt, &revokedAt)
	if err != nil {
		return nil, ErrInvalidKey
	}

	if revokedAt != nil {
		return nil, ErrKeyRevoked
	}
	if expiresAt != nil && expiresAt.Before(time.Now()) {
		return nil, ErrKeyExpired
	}

	if err := bcrypt.CompareHashAndPassword([]byte(keyHash), []byte(rawKey)); err != nil {
		return nil, ErrInvalidKey
	}

	// Update last_used_at
	_, _ = a.db.Exec(ctx, `UPDATE api_keys SET last_used_at = NOW() WHERE key_prefix = $1`, prefix)

	// Fetch user
	var user domain.User
	err = a.db.QueryRow(ctx, `
		SELECT id, external_id, email, display_name, groups, is_service, created_at, updated_at
		FROM users WHERE id = $1`, userID,
	).Scan(&user.ID, &user.ExternalID, &user.Email, &user.DisplayName,
		&user.Groups, &user.IsService, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, err
	}

	return &user, nil
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

type authError string

func (e authError) Error() string { return string(e) }

const (
	ErrInvalidKey authError = "invalid api key"
	ErrKeyRevoked authError = "api key revoked"
	ErrKeyExpired authError = "api key expired"
)
