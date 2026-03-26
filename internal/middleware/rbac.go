package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trashguy/simple-dms/internal/domain"
)

type RBACMiddleware struct {
	db *pgxpool.Pool
}

func NewRBACMiddleware(db *pgxpool.Pool) *RBACMiddleware {
	return &RBACMiddleware{db: db}
}

// RequireRole enforces a minimum global role (checks all OUs).
func (rbac *RBACMiddleware) RequireRole(minRole domain.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := UserFromContext(r.Context())
			if user == nil {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
				return
			}

			effectiveRole := rbac.ResolveRole(r.Context(), user.Groups, nil)
			if !effectiveRole.AtLeast(minRole) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "insufficient permissions"})
				return
			}

			ctx := context.WithValue(r.Context(), RoleContextKey, effectiveRole)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRoleForOU enforces a minimum role scoped to a specific OU.
func (rbac *RBACMiddleware) RequireRoleForOU(minRole domain.Role, ouIDParam func(r *http.Request) *uuid.UUID) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := UserFromContext(r.Context())
			if user == nil {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not authenticated"})
				return
			}

			ouID := ouIDParam(r)
			effectiveRole := rbac.ResolveRole(r.Context(), user.Groups, ouID)
			if !effectiveRole.AtLeast(minRole) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "insufficient permissions"})
				return
			}

			ctx := context.WithValue(r.Context(), RoleContextKey, effectiveRole)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ResolveRole returns the highest role a user has for a given OU.
// Returns RoleNone (default deny) if no mapping matches.
func (rbac *RBACMiddleware) ResolveRole(ctx context.Context, groups []string, ouID *uuid.UUID) domain.Role {
	if len(groups) == 0 {
		return domain.RoleNone
	}

	bestRole := domain.RoleNone

	rows, err := rbac.db.Query(ctx, `
		SELECT role FROM group_role_mappings
		WHERE "group" = ANY($1)
		AND (ou_id IS NULL OR ou_id = $2)`, groups, ouID)
	if err != nil {
		return domain.RoleNone
	}
	defer rows.Close()

	for rows.Next() {
		var roleStr string
		if err := rows.Scan(&roleStr); err != nil {
			continue
		}
		role := domain.Role(roleStr)
		if role.AtLeast(bestRole) {
			bestRole = role
		}
	}

	return bestRole
}

// CanViewDocument checks if a user can read a document based on visibility rules.
// This is separate from role-based write access.
func (rbac *RBACMiddleware) CanViewDocument(ctx context.Context, user *domain.User, doc *domain.Document) bool {
	if user == nil {
		return false
	}

	switch doc.Visibility {
	case domain.VisibilityInternal:
		// All authenticated users can view internal documents
		return true

	case domain.VisibilityRestricted:
		// User has OU role OR user's groups match access groups
		role := rbac.ResolveRole(ctx, user.Groups, &doc.OUID)
		if role.HasAccess() {
			return true
		}
		// Check document_access_groups
		return rbac.userInAccessGroups(ctx, user.Groups, doc.ID)

	case domain.VisibilityPrivate:
		// User must have a role in the document's OU
		role := rbac.ResolveRole(ctx, user.Groups, &doc.OUID)
		return role.HasAccess()

	default:
		return false
	}
}

// UserOUIDs returns all OU IDs where the user has at least viewer access.
func (rbac *RBACMiddleware) UserOUIDs(ctx context.Context, groups []string) []uuid.UUID {
	if len(groups) == 0 {
		return nil
	}

	rows, err := rbac.db.Query(ctx, `
		SELECT DISTINCT ou_id FROM group_role_mappings
		WHERE "group" = ANY($1) AND ou_id IS NOT NULL`, groups)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var ouIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			continue
		}
		ouIDs = append(ouIDs, id)
	}
	return ouIDs
}

// HasGlobalRole checks if user has any global (non-OU-scoped) role.
func (rbac *RBACMiddleware) HasGlobalRole(ctx context.Context, groups []string) bool {
	if len(groups) == 0 {
		return false
	}

	var count int
	err := rbac.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM group_role_mappings
		WHERE "group" = ANY($1) AND ou_id IS NULL`, groups).Scan(&count)
	if err != nil {
		return false
	}
	return count > 0
}

func (rbac *RBACMiddleware) userInAccessGroups(ctx context.Context, userGroups []string, documentID uuid.UUID) bool {
	if len(userGroups) == 0 {
		return false
	}

	var count int
	err := rbac.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM document_access_groups
		WHERE document_id = $1 AND group_name = ANY($2)`,
		documentID, userGroups).Scan(&count)
	if err != nil {
		return false
	}
	return count > 0
}
