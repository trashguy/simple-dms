package handler

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/trashguy/simple-dms/internal/config"
	"github.com/trashguy/simple-dms/internal/oidc"
)

type AuthHandler struct {
	db       *pgxpool.Pool
	provider *oidc.Provider
	jwtCfg   config.JWTConfig
	logger   *slog.Logger
}

func NewAuthHandler(db *pgxpool.Pool, provider *oidc.Provider, jwtCfg config.JWTConfig, logger *slog.Logger) *AuthHandler {
	return &AuthHandler{db: db, provider: provider, jwtCfg: jwtCfg, logger: logger}
}

func (h *AuthHandler) Routes(r chi.Router) {
	r.Get("/login", h.Login)
	r.Get("/callback", h.Callback)
	r.Get("/me", h.Me)
}

// Login godoc
// @Summary      Initiate OIDC login
// @Description  Redirects the user to the OIDC provider for authentication
// @Tags         auth
// @Produce      json
// @Success      307 "Redirect to OIDC provider"
// @Router       /auth/login [get]
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	state := generateState()
	http.SetCookie(w, &http.Cookie{
		Name:     "oauth_state",
		Value:    state,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   300,
		Path:     "/",
	})
	http.Redirect(w, r, h.provider.AuthCodeURL(state), http.StatusTemporaryRedirect)
}

// Callback godoc
// @Summary      OIDC callback
// @Description  Handles the OIDC provider callback, exchanges the code for a token, and creates a session
// @Tags         auth
// @Produce      json
// @Param        state query string true "OAuth state parameter"
// @Param        code query string true "Authorization code"
// @Success      200 {object} map[string]string "Session token and user ID"
// @Failure      400 {object} map[string]string
// @Failure      401 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /auth/callback [get]
func (h *AuthHandler) Callback(w http.ResponseWriter, r *http.Request) {
	stateCookie, err := r.Cookie("oauth_state")
	if err != nil || stateCookie.Value != r.URL.Query().Get("state") {
		writeError(w, http.StatusBadRequest, "invalid state")
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		writeError(w, http.StatusBadRequest, "missing code")
		return
	}

	oauth2Token, err := h.provider.Exchange(r.Context(), code)
	if err != nil {
		h.logger.Error("token exchange failed", "error", err)
		writeError(w, http.StatusInternalServerError, "token exchange failed")
		return
	}

	rawIDToken, ok := oauth2Token.Extra("id_token").(string)
	if !ok {
		writeError(w, http.StatusInternalServerError, "missing id_token")
		return
	}

	claims, err := h.provider.VerifyToken(r.Context(), rawIDToken)
	if err != nil {
		h.logger.Error("token verification failed", "error", err)
		writeError(w, http.StatusUnauthorized, "invalid token")
		return
	}

	// Upsert user
	var userID uuid.UUID
	err = h.db.QueryRow(r.Context(), `
		INSERT INTO users (external_id, email, display_name, groups)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (external_id) DO UPDATE SET
			email = EXCLUDED.email,
			display_name = EXCLUDED.display_name,
			groups = EXCLUDED.groups,
			updated_at = NOW()
		RETURNING id`,
		claims.Subject, claims.Email, claims.DisplayName, claims.Groups,
	).Scan(&userID)
	if err != nil {
		h.logger.Error("user upsert failed", "error", err)
		writeError(w, http.StatusInternalServerError, "user sync failed")
		return
	}

	// Issue session JWT
	sessionToken, err := h.issueJWT(userID)
	if err != nil {
		h.logger.Error("jwt creation failed", "error", err)
		writeError(w, http.StatusInternalServerError, "session creation failed")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    sessionToken,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(h.jwtCfg.Expiry.Seconds()),
		Path:     "/",
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"token":   sessionToken,
		"user_id": userID.String(),
	})
}

// Me godoc
// @Summary      Get current user
// @Description  Returns information about the currently authenticated user
// @Tags         auth
// @Produce      json
// @Success      200 {object} map[string]string
// @Router       /auth/me [get]
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	// This will be called through auth middleware
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (h *AuthHandler) issueJWT(userID uuid.UUID) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"sub": userID.String(),
		"iat": now.Unix(),
		"exp": now.Add(h.jwtCfg.Expiry).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(h.jwtCfg.Secret))
}

// API Key management

type apiKeyCreateRequest struct {
	Name    string   `json:"name"`
	UserID  string   `json:"user_id"`
	Scopes  []string `json:"scopes"`
	ExpDays *int     `json:"expires_in_days,omitempty"`
}

type apiKeyResponse struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	KeyPrefix string  `json:"key_prefix"`
	RawKey    string  `json:"key,omitempty"` // only returned on creation
	UserID    string  `json:"user_id"`
	Scopes    []string `json:"scopes"`
	ExpiresAt *string `json:"expires_at,omitempty"`
	CreatedAt string  `json:"created_at"`
}

func (h *AuthHandler) APIKeyRoutes(r chi.Router) {
	r.Post("/", h.CreateAPIKey)
	r.Get("/", h.ListAPIKeys)
	r.Delete("/{id}", h.RevokeAPIKey)
}

// CreateAPIKey godoc
// @Summary      Create an API key
// @Description  Generates a new API key for programmatic access
// @Tags         api-keys
// @Accept       json
// @Produce      json
// @Param        body body apiKeyCreateRequest true "API key to create"
// @Success      201 {object} apiKeyResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/api-keys [post]
func (h *AuthHandler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req apiKeyCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" || req.UserID == "" {
		writeError(w, http.StatusBadRequest, "name and user_id required")
		return
	}

	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid user_id")
		return
	}

	// Generate random key
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		writeError(w, http.StatusInternalServerError, "key generation failed")
		return
	}
	rawKey := "sdms_" + base64.RawURLEncoding.EncodeToString(rawBytes)
	prefix := rawKey[:8]

	hash, err := bcrypt.GenerateFromPassword([]byte(rawKey), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key hashing failed")
		return
	}

	id := uuid.New()
	var expiresAt *time.Time
	if req.ExpDays != nil && *req.ExpDays > 0 {
		t := time.Now().AddDate(0, 0, *req.ExpDays)
		expiresAt = &t
	}

	_, err = h.db.Exec(r.Context(), `
		INSERT INTO api_keys (id, name, key_hash, key_prefix, user_id, scopes, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		id, req.Name, string(hash), prefix, userID, req.Scopes, expiresAt,
	)
	if err != nil {
		h.logger.Error("api key creation failed", "error", err)
		writeError(w, http.StatusInternalServerError, "key creation failed")
		return
	}

	resp := apiKeyResponse{
		ID:        id.String(),
		Name:      req.Name,
		KeyPrefix: prefix,
		RawKey:    rawKey,
		UserID:    userID.String(),
		Scopes:    req.Scopes,
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	if expiresAt != nil {
		s := expiresAt.Format(time.RFC3339)
		resp.ExpiresAt = &s
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(resp)
}

// ListAPIKeys godoc
// @Summary      List API keys
// @Description  Returns all active (non-revoked) API keys
// @Tags         api-keys
// @Produce      json
// @Success      200 {array} apiKeyResponse
// @Failure      500 {object} map[string]string
// @Router       /api/v1/api-keys [get]
func (h *AuthHandler) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(r.Context(), `
		SELECT id, name, key_prefix, user_id, scopes, expires_at, created_at, revoked_at
		FROM api_keys WHERE revoked_at IS NULL
		ORDER BY created_at DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	defer rows.Close()

	var keys []apiKeyResponse
	for rows.Next() {
		var (
			id, name, prefix string
			userID           uuid.UUID
			scopes           []string
			expiresAt        *time.Time
			createdAt        time.Time
			revokedAt        *time.Time
		)
		if err := rows.Scan(&id, &name, &prefix, &userID, &scopes, &expiresAt, &createdAt, &revokedAt); err != nil {
			continue
		}
		resp := apiKeyResponse{
			ID:        id,
			Name:      name,
			KeyPrefix: prefix,
			UserID:    userID.String(),
			Scopes:    scopes,
			CreatedAt: createdAt.Format(time.RFC3339),
		}
		if expiresAt != nil {
			s := expiresAt.Format(time.RFC3339)
			resp.ExpiresAt = &s
		}
		keys = append(keys, resp)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(keys)
}

// RevokeAPIKey godoc
// @Summary      Revoke an API key
// @Description  Revokes an active API key by ID
// @Tags         api-keys
// @Produce      json
// @Param        id path string true "API key UUID"
// @Success      204 "No Content"
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/api-keys/{id} [delete]
func (h *AuthHandler) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	keyID, err := uuid.Parse(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	tag, err := h.db.Exec(r.Context(),
		`UPDATE api_keys SET revoked_at = NOW() WHERE id = $1 AND revoked_at IS NULL`, keyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "revoke failed")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "key not found or already revoked")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func generateState() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

