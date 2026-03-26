package ui

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trashguy/simple-dms/internal/config"
	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/middleware"
)

func sessionAuth(db *pgxpool.Pool, jwtCfg config.JWTConfig, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie("session")
			if err != nil {
				// Dev mode: create a dev user if no OIDC configured
				if jwtCfg.Secret == "dev-secret-change-me" {
					user := &domain.User{
						ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
						ExternalID:  "dev-user",
						Email:       "dev@localhost",
						DisplayName: "Dev User",
						Groups:      []string{"admin", "approvers"},
						IsService:   false,
					}
					ctx := context.WithValue(r.Context(), middleware.UserContextKey, user)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			token, err := jwt.Parse(cookie.Value, func(t *jwt.Token) (any, error) {
				return []byte(jwtCfg.Secret), nil
			})
			if err != nil || !token.Valid {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			sub, _ := claims["sub"].(string)
			userID, err := uuid.Parse(sub)
			if err != nil {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			var user domain.User
			err = db.QueryRow(r.Context(), `
				SELECT id, external_id, email, display_name, groups, is_service, created_at, updated_at
				FROM users WHERE id = $1`, userID,
			).Scan(&user.ID, &user.ExternalID, &user.Email, &user.DisplayName,
				&user.Groups, &user.IsService, &user.CreatedAt, &user.UpdatedAt)
			if err != nil {
				logger.Warn("session user not found", "user_id", userID, "error", err)
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			ctx := context.WithValue(r.Context(), middleware.UserContextKey, &user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
