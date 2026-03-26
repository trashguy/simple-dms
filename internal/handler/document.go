package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/service"
)

// --- Request/Response DTOs ---

type createDocumentRequest struct {
	Title   string              `json:"title"`
	Type    domain.DocumentType `json:"type"`
	OUID    uuid.UUID           `json:"ou_id"`
	Content string              `json:"content"`
	OUSlug  string              `json:"ou_slug"`
}

type updateContentRequest struct {
	Content    string `json:"content"`
	ChangeNote string `json:"change_note"`
}

type documentResponse struct {
	ID             uuid.UUID            `json:"id"`
	DocumentNumber string               `json:"document_number"`
	Title          string               `json:"title"`
	Type           domain.DocumentType  `json:"type"`
	Status         domain.DocumentStatus `json:"status"`
	OUID           uuid.UUID            `json:"ou_id"`
	CurrentVersion int                  `json:"current_version"`
	CreatedBy      uuid.UUID            `json:"created_by"`
	CreatedAt      time.Time            `json:"created_at"`
	UpdatedAt      time.Time            `json:"updated_at"`
}

type contentResponse struct {
	Content string `json:"content"`
}

type versionResponse struct {
	ID            uuid.UUID `json:"id"`
	DocumentID    uuid.UUID `json:"document_id"`
	VersionNumber int       `json:"version_number"`
	ContentHash   string    `json:"content_hash"`
	ChangeNote    string    `json:"change_note"`
	CreatedBy     uuid.UUID `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
	SizeBytes     int64     `json:"size_bytes"`
}

// --- Document Handler ---

type DocumentHandler struct {
	svc *service.DocumentService
}

func NewDocumentHandler(svc *service.DocumentService) *DocumentHandler {
	return &DocumentHandler{svc: svc}
}

func (h *DocumentHandler) Routes(r chi.Router) {
	r.Post("/documents", h.Create)
	r.Get("/documents", h.List)
	r.Get("/documents/{id}", h.GetByID)
	r.Get("/documents/{id}/content", h.GetContent)
	r.Put("/documents/{id}/content", h.UpdateContent)
	r.Delete("/documents/{id}", h.Delete)
}

// Create godoc
// @Summary      Create a new document
// @Description  Creates a new document as a draft with initial content
// @Tags         documents
// @Accept       json
// @Produce      json
// @Param        body body createDocumentRequest true "Document creation request"
// @Success      201 {object} documentResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/documents [post]
func (h *DocumentHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createDocumentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	// TODO: get from auth context
	userID := uuid.Nil

	doc, err := h.svc.Create(r.Context(), service.CreateDocumentInput{
		Title:     req.Title,
		Type:      req.Type,
		OUID:      req.OUID,
		Content:   req.Content,
		CreatedBy: userID,
		OUSlug:    req.OUSlug,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusCreated, toDocumentResponse(doc))
}

// List godoc
// @Summary      List documents
// @Description  Returns a filtered, paginated list of documents
// @Tags         documents
// @Produce      json
// @Param        q        query string false "Search query"
// @Param        ou_id    query string false "Organizational unit UUID"
// @Param        type     query string false "Document type filter"
// @Param        status   query string false "Document status filter"
// @Param        page     query int    false "Page number"
// @Param        per_page query int    false "Results per page"
// @Success      200 {array}  documentResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/documents [get]
func (h *DocumentHandler) List(w http.ResponseWriter, r *http.Request) {
	filter := repository.DocumentFilter{
		Query: r.URL.Query().Get("q"),
	}

	if v := r.URL.Query().Get("ou_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid ou_id"})
			return
		}
		filter.OUID = &id
	}

	if v := r.URL.Query().Get("type"); v != "" {
		t := domain.DocumentType(v)
		filter.Type = &t
	}

	if v := r.URL.Query().Get("status"); v != "" {
		s := domain.DocumentStatus(v)
		filter.Status = &s
	}

	if v := r.URL.Query().Get("page"); v != "" {
		page, err := strconv.Atoi(v)
		if err == nil {
			filter.Page = page
		}
	}

	if v := r.URL.Query().Get("per_page"); v != "" {
		pp, err := strconv.Atoi(v)
		if err == nil {
			filter.PerPage = pp
		}
	}

	docs, err := h.svc.List(r.Context(), filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	resp := make([]documentResponse, len(docs))
	for i, d := range docs {
		resp[i] = toDocumentResponse(&d)
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetByID godoc
// @Summary      Get a document by ID
// @Description  Returns a single document by its UUID
// @Tags         documents
// @Produce      json
// @Param        id path string true "Document UUID"
// @Success      200 {object} documentResponse
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/documents/{id} [get]
func (h *DocumentHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document id"})
		return
	}

	doc, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "document not found"})
		return
	}

	writeJSON(w, http.StatusOK, toDocumentResponse(doc))
}

// GetContent godoc
// @Summary      Get document content
// @Description  Returns the current content of a document
// @Tags         documents
// @Produce      json
// @Param        id path string true "Document UUID"
// @Success      200 {object} contentResponse
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/documents/{id}/content [get]
func (h *DocumentHandler) GetContent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document id"})
		return
	}

	content, err := h.svc.GetContent(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "content not found"})
		return
	}

	writeJSON(w, http.StatusOK, contentResponse{Content: content})
}

// UpdateContent godoc
// @Summary      Update document content
// @Description  Updates the content of a document and creates a new version
// @Tags         documents
// @Accept       json
// @Produce      json
// @Param        id   path string               true "Document UUID"
// @Param        body body updateContentRequest  true "Content update request"
// @Success      200 {object} versionResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/documents/{id}/content [put]
func (h *DocumentHandler) UpdateContent(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document id"})
		return
	}

	var req updateContentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	// TODO: get from auth context
	userID := uuid.Nil

	ver, err := h.svc.UpdateContent(r.Context(), id, req.Content, req.ChangeNote, userID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, toVersionResponse(ver))
}

// Delete godoc
// @Summary      Delete a document
// @Description  Deletes a document by its UUID
// @Tags         documents
// @Param        id path string true "Document UUID"
// @Success      204
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/documents/{id} [delete]
func (h *DocumentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document id"})
		return
	}

	if err := h.svc.Delete(r.Context(), id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// --- Helpers ---

func toDocumentResponse(doc *domain.Document) documentResponse {
	return documentResponse{
		ID:             doc.ID,
		DocumentNumber: doc.DocumentNumber,
		Title:          doc.Title,
		Type:           doc.Type,
		Status:         doc.Status,
		OUID:           doc.OUID,
		CurrentVersion: doc.CurrentVersion,
		CreatedBy:      doc.CreatedBy,
		CreatedAt:      doc.CreatedAt,
		UpdatedAt:      doc.UpdatedAt,
	}
}

func toVersionResponse(ver *domain.Version) versionResponse {
	return versionResponse{
		ID:            ver.ID,
		DocumentID:    ver.DocumentID,
		VersionNumber: ver.VersionNumber,
		ContentHash:   ver.ContentHash,
		ChangeNote:    ver.ChangeNote,
		CreatedBy:     ver.CreatedBy,
		CreatedAt:     ver.CreatedAt,
		SizeBytes:     ver.SizeBytes,
	}
}

