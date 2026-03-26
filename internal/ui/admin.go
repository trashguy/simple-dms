package ui

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/middleware"
)

func (h *Handler) AdminIndex(w http.ResponseWriter, r *http.Request) {
	h.renderer.Render(w, "admin/index", pageData(r, "Admin", "admin", nil))
}

func (h *Handler) AdminAPIKeys(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := h.db.Query(ctx, `
		SELECT id, name, key_prefix, user_id, scopes, expires_at, created_at
		FROM api_keys
		WHERE revoked_at IS NULL
		ORDER BY created_at DESC`)
	if err != nil {
		h.logger.Error("failed to list API keys", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var keys []APIKeyRow
	for rows.Next() {
		var k APIKeyRow
		var userID uuid.UUID
		var scopes []string
		var expiresAt *time.Time
		var createdAt time.Time

		if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &userID, &scopes, &expiresAt, &createdAt); err != nil {
			h.logger.Error("failed to scan API key row", "error", err)
			continue
		}
		k.UserID = userID.String()
		k.Scopes = scopes
		if expiresAt != nil {
			k.ExpiresAt = expiresAt.Format("Jan 2, 2006")
		}
		k.CreatedAt = createdAt.Format("Jan 2, 2006")
		keys = append(keys, k)
	}

	h.renderer.Render(w, "admin/api_keys", pageData(r, "API Keys", "admin", keys))
}

func (h *Handler) AdminCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	name := r.FormValue("name")
	expiresInDays := r.FormValue("expires_in_days")

	// Generate random API key
	rawKeyBytes := make([]byte, 32)
	if _, err := rand.Read(rawKeyBytes); err != nil {
		h.logger.Error("failed to generate API key", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	rawKey := hex.EncodeToString(rawKeyBytes)
	keyPrefix := rawKey[:8]

	keyHash, err := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.DefaultCost)
	if err != nil {
		h.logger.Error("failed to hash API key", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var expiresAt *time.Time
	if expiresInDays != "" {
		days, err := strconv.Atoi(expiresInDays)
		if err == nil && days > 0 {
			t := time.Now().AddDate(0, 0, days)
			expiresAt = &t
		}
	}

	id := uuid.New()
	_, err = h.db.Exec(ctx, `
		INSERT INTO api_keys (id, name, key_hash, key_prefix, user_id, scopes, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())`,
		id, name, string(keyHash), keyPrefix, user.ID, []string{"read", "write"}, expiresAt,
	)
	if err != nil {
		h.logger.Error("failed to create API key", "error", err)
		http.Error(w, "Failed to create API key", http.StatusInternalServerError)
		return
	}

	// Show the key once - set it as a flash or return it
	w.Header().Set("HX-Redirect", "/admin/api-keys")
	fmt.Fprintf(w, "API key created: %s (save this, it will not be shown again)", rawKey)
}

func (h *Handler) AdminRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid API key ID", http.StatusBadRequest)
		return
	}

	tag, err := h.db.Exec(ctx, `UPDATE api_keys SET revoked_at = NOW() WHERE id = $1`, id)
	if err != nil {
		h.logger.Error("failed to revoke API key", "error", err)
		http.Error(w, "Failed to revoke API key", http.StatusInternalServerError)
		return
	}
	if tag.RowsAffected() == 0 {
		http.Error(w, "API key not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) AdminApprovalRules(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rules, err := h.approvalRepo.ListRules(ctx, nil, nil)
	if err != nil {
		h.logger.Error("failed to list approval rules", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var rows []ApprovalRuleRow
	for _, rule := range rules {
		// Look up OU name
		ouName := rule.OUID.String()
		ou, err := h.ouRepo.GetByID(ctx, rule.OUID)
		if err == nil {
			ouName = ou.Name
		}

		rows = append(rows, ApprovalRuleRow{
			ID:            rule.ID.String(),
			OUName:        ouName,
			OUID:          rule.OUID.String(),
			DocumentType:  string(rule.DocumentType),
			MinApprovals:  rule.MinApprovals,
			ApproverGroup: rule.ApproverGroup,
		})
	}

	// Also load OUs for the create form
	ous, err := h.ouRepo.List(ctx)
	if err != nil {
		h.logger.Error("failed to list OUs for form", "error", err)
	}
	var ouOptions []OUOption
	for _, ou := range ous {
		ouOptions = append(ouOptions, OUOption{
			ID:   ou.ID.String(),
			Name: ou.Name,
			Path: ou.Path,
		})
	}

	data := struct {
		Rules []ApprovalRuleRow
		OUs   []OUOption
	}{
		Rules: rows,
		OUs:   ouOptions,
	}

	h.renderer.Render(w, "admin/approval_rules", pageData(r, "Approval Rules", "admin", data))
}

func (h *Handler) AdminCreateRule(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	ouIDStr := r.FormValue("ou_id")
	docType := r.FormValue("document_type")
	minApprovalsStr := r.FormValue("min_approvals")
	approverGroup := r.FormValue("approver_group")

	ouID, err := uuid.Parse(ouIDStr)
	if err != nil {
		http.Error(w, "Invalid OU ID", http.StatusBadRequest)
		return
	}

	minApprovals, err := strconv.Atoi(minApprovalsStr)
	if err != nil || minApprovals < 1 {
		http.Error(w, "Invalid min approvals", http.StatusBadRequest)
		return
	}

	rule := &domain.ApprovalRule{
		OUID:          ouID,
		DocumentType:  domain.DocumentType(docType),
		MinApprovals:  minApprovals,
		ApproverGroup: approverGroup,
	}

	if err := h.approvalRepo.CreateRule(ctx, rule); err != nil {
		h.logger.Error("failed to create approval rule", "error", err)
		http.Error(w, "Failed to create rule", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/admin/approval-rules", http.StatusSeeOther)
}

func (h *Handler) AdminDeleteRule(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid rule ID", http.StatusBadRequest)
		return
	}

	if err := h.approvalRepo.DeleteRule(ctx, id); err != nil {
		h.logger.Error("failed to delete approval rule", "error", err)
		http.Error(w, "Failed to delete rule", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) AdminRoleMappings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := h.db.Query(ctx, `
		SELECT grm.id, grm."group", grm.role, grm.ou_id
		FROM group_role_mappings grm
		ORDER BY grm."group"`)
	if err != nil {
		h.logger.Error("failed to list role mappings", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var mappings []RoleMappingRow
	for rows.Next() {
		var m RoleMappingRow
		var id uuid.UUID
		var ouID *uuid.UUID

		if err := rows.Scan(&id, &m.Group, &m.Role, &ouID); err != nil {
			h.logger.Error("failed to scan role mapping", "error", err)
			continue
		}
		m.ID = id.String()
		if ouID != nil {
			m.OUID = ouID.String()
			ou, err := h.ouRepo.GetByID(ctx, *ouID)
			if err == nil {
				m.OUName = ou.Name
			}
		}
		mappings = append(mappings, m)
	}

	h.renderer.Render(w, "admin/role_mappings", pageData(r, "Role Mappings", "admin", mappings))
}
