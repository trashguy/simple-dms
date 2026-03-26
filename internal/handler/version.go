package handler

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/service"
)

type VersionHandler struct {
	versions *repository.VersionRepository
	docSvc   *service.DocumentService
}

func NewVersionHandler(versions *repository.VersionRepository, docSvc *service.DocumentService) *VersionHandler {
	return &VersionHandler{
		versions: versions,
		docSvc:   docSvc,
	}
}

func (h *VersionHandler) Routes(r chi.Router) {
	r.Get("/documents/{id}/versions", h.ListVersions)
	r.Get("/documents/{id}/versions/{num}/content", h.GetVersionContent)
}

// ListVersions godoc
// @Summary      List document versions
// @Description  Returns all versions of a document
// @Tags         versions
// @Produce      json
// @Param        id path string true "Document UUID"
// @Success      200 {array}  versionResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/documents/{id}/versions [get]
func (h *VersionHandler) ListVersions(w http.ResponseWriter, r *http.Request) {
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document id"})
		return
	}

	versions, err := h.versions.ListByDocument(r.Context(), docID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	resp := make([]versionResponse, len(versions))
	for i, v := range versions {
		resp[i] = domainVersionToResponse(&v)
	}
	writeJSON(w, http.StatusOK, resp)
}

// GetVersionContent godoc
// @Summary      Get version content
// @Description  Returns the content of a specific document version
// @Tags         versions
// @Produce      json
// @Param        id  path string true "Document UUID"
// @Param        num path int    true "Version number"
// @Success      200 {object} contentResponse
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/documents/{id}/versions/{num}/content [get]
func (h *VersionHandler) GetVersionContent(w http.ResponseWriter, r *http.Request) {
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid document id"})
		return
	}

	num, err := strconv.Atoi(chi.URLParam(r, "num"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid version number"})
		return
	}

	content, err := h.docSvc.GetVersionContent(r.Context(), docID, num)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "version content not found"})
		return
	}

	writeJSON(w, http.StatusOK, contentResponse{Content: content})
}

func domainVersionToResponse(ver *domain.Version) versionResponse {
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
