package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/service"
)

type TemplateHandler struct {
	svc *service.TemplateService
}

func NewTemplateHandler(svc *service.TemplateService) *TemplateHandler {
	return &TemplateHandler{svc: svc}
}

func (h *TemplateHandler) Routes(r chi.Router) {
	r.Post("/templates", h.Create)
	r.Get("/templates", h.List)
	r.Get("/templates/{id}", h.GetByID)
	r.Get("/templates/{id}/content", h.GetContent)
	r.Put("/templates/{id}", h.Update)
	r.Delete("/templates/{id}", h.Delete)
}

type createTemplateRequest struct {
	Name         string `json:"name"`
	DocumentType string `json:"document_type"`
	Content      string `json:"content"`
	IsDefault    bool   `json:"is_default"`
	CreatedBy    string `json:"created_by"`
}

type updateTemplateRequest struct {
	Name      *string `json:"name"`
	Content   *string `json:"content"`
	IsDefault *bool   `json:"is_default"`
}

type templateResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	DocumentType string `json:"document_type"`
	S3Key        string `json:"s3_key"`
	ContentHash  string `json:"content_hash"`
	Version      int    `json:"version"`
	IsDefault    bool   `json:"is_default"`
	CreatedBy    string `json:"created_by"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type templateContentResponse struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

func toTemplateResponse(t *domain.Template) templateResponse {
	return templateResponse{
		ID:           t.ID.String(),
		Name:         t.Name,
		DocumentType: string(t.DocumentType),
		S3Key:        t.S3Key,
		ContentHash:  t.ContentHash,
		Version:      t.Version,
		IsDefault:    t.IsDefault,
		CreatedBy:    t.CreatedBy.String(),
		CreatedAt:    t.CreatedAt.Format(time.RFC3339),
		UpdatedAt:    t.UpdatedAt.Format(time.RFC3339),
	}
}

// Create godoc
// @Summary      Create a template
// @Description  Creates a new document template and stores its content
// @Tags         templates
// @Accept       json
// @Produce      json
// @Param        body body createTemplateRequest true "Template to create"
// @Success      201 {object} templateResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/templates [post]
func (h *TemplateHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}

	if req.Name == "" || req.DocumentType == "" || req.Content == "" || req.CreatedBy == "" {
		http.Error(w, `{"error":"name, document_type, content, and created_by are required"}`, http.StatusBadRequest)
		return
	}

	createdBy, err := uuid.Parse(req.CreatedBy)
	if err != nil {
		http.Error(w, `{"error":"invalid created_by UUID"}`, http.StatusBadRequest)
		return
	}

	tmpl, err := h.svc.Create(r.Context(), service.CreateTemplateInput{
		Name:         req.Name,
		DocumentType: domain.DocumentType(req.DocumentType),
		Content:      req.Content,
		IsDefault:    req.IsDefault,
		CreatedBy:    createdBy,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(toTemplateResponse(tmpl))
}

// List godoc
// @Summary      List templates
// @Description  Returns all templates, optionally filtered by document type
// @Tags         templates
// @Accept       json
// @Produce      json
// @Param        type query string false "Filter by document type"
// @Success      200 {array} templateResponse
// @Failure      500 {object} map[string]string
// @Router       /api/v1/templates [get]
func (h *TemplateHandler) List(w http.ResponseWriter, r *http.Request) {
	var docType *domain.DocumentType
	if t := r.URL.Query().Get("type"); t != "" {
		dt := domain.DocumentType(t)
		docType = &dt
	}

	templates, err := h.svc.List(r.Context(), docType)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	resp := make([]templateResponse, len(templates))
	for i := range templates {
		resp[i] = toTemplateResponse(&templates[i])
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// GetByID godoc
// @Summary      Get a template
// @Description  Returns a single template by ID
// @Tags         templates
// @Accept       json
// @Produce      json
// @Param        id path string true "Template UUID"
// @Success      200 {object} templateResponse
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/templates/{id} [get]
func (h *TemplateHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, `{"error":"invalid template ID"}`, http.StatusBadRequest)
		return
	}

	tmpl, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toTemplateResponse(tmpl))
}

// GetContent godoc
// @Summary      Get template content
// @Description  Returns the raw content of a template
// @Tags         templates
// @Accept       json
// @Produce      json
// @Param        id path string true "Template UUID"
// @Success      200 {object} templateContentResponse
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/templates/{id}/content [get]
func (h *TemplateHandler) GetContent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, `{"error":"invalid template ID"}`, http.StatusBadRequest)
		return
	}

	content, err := h.svc.GetContent(r.Context(), id)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(templateContentResponse{
		ID:      id.String(),
		Content: content,
	})
}

// Update godoc
// @Summary      Update a template
// @Description  Updates an existing template's name, content, or default status
// @Tags         templates
// @Accept       json
// @Produce      json
// @Param        id path string true "Template UUID"
// @Param        body body updateTemplateRequest true "Fields to update"
// @Success      200 {object} templateResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/templates/{id} [put]
func (h *TemplateHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, `{"error":"invalid template ID"}`, http.StatusBadRequest)
		return
	}

	var req updateTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}

	tmpl, err := h.svc.Update(r.Context(), id, service.UpdateTemplateInput{
		Name:      req.Name,
		Content:   req.Content,
		IsDefault: req.IsDefault,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(toTemplateResponse(tmpl))
}

// Delete godoc
// @Summary      Delete a template
// @Description  Deletes a template by ID
// @Tags         templates
// @Accept       json
// @Produce      json
// @Param        id path string true "Template UUID"
// @Success      204 "No Content"
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/templates/{id} [delete]
func (h *TemplateHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, `{"error":"invalid template ID"}`, http.StatusBadRequest)
		return
	}

	if err := h.svc.Delete(r.Context(), id); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
