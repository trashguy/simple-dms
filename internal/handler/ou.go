package handler

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/repository"
)

type OUHandler struct {
	repo *repository.OURepository
}

func NewOUHandler(repo *repository.OURepository) *OUHandler {
	return &OUHandler{repo: repo}
}

type createOURequest struct {
	Name     string     `json:"name"`
	Slug     string     `json:"slug"`
	ParentID *uuid.UUID `json:"parent_id,omitempty"`
}

type updateOURequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type ouResponse struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Slug      string     `json:"slug"`
	ParentID  *uuid.UUID `json:"parent_id,omitempty"`
	Path      string     `json:"path"`
	Depth     int        `json:"depth"`
	CreatedAt string     `json:"created_at"`
	UpdatedAt string     `json:"updated_at"`
}

func (h *OUHandler) Routes(r chi.Router) {
	r.Post("/", h.Create)
	r.Get("/", h.List)
	r.Get("/{id}", h.GetByID)
	r.Put("/{id}", h.Update)
	r.Delete("/{id}", h.Delete)
	r.Get("/{id}/children", h.ListChildren)
}

// Create godoc
// @Summary      Create an organizational unit
// @Description  Creates a new organizational unit with optional parent
// @Tags         organizational-units
// @Accept       json
// @Produce      json
// @Param        body body createOURequest true "OU to create"
// @Success      201 {object} ouResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/ous [post]
func (h *OUHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createOURequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" || req.Slug == "" {
		writeError(w, http.StatusBadRequest, "name and slug are required")
		return
	}

	ou, err := h.repo.Create(r.Context(), req.Name, req.Slug, req.ParentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, ouResponse{
		ID:        ou.ID,
		Name:      ou.Name,
		Slug:      ou.Slug,
		ParentID:  ou.ParentID,
		Path:      ou.Path,
		Depth:     ou.Depth,
		CreatedAt: ou.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: ou.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// List godoc
// @Summary      List organizational units
// @Description  Returns all organizational units
// @Tags         organizational-units
// @Accept       json
// @Produce      json
// @Success      200 {array} ouResponse
// @Failure      500 {object} map[string]string
// @Router       /api/v1/ous [get]
func (h *OUHandler) List(w http.ResponseWriter, r *http.Request) {
	ous, err := h.repo.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := make([]ouResponse, len(ous))
	for i, ou := range ous {
		resp[i] = ouResponse{
			ID:        ou.ID,
			Name:      ou.Name,
			Slug:      ou.Slug,
			ParentID:  ou.ParentID,
			Path:      ou.Path,
			Depth:     ou.Depth,
			CreatedAt: ou.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			UpdatedAt: ou.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

// GetByID godoc
// @Summary      Get an organizational unit
// @Description  Returns a single organizational unit by ID
// @Tags         organizational-units
// @Accept       json
// @Produce      json
// @Param        id path string true "OU UUID"
// @Success      200 {object} ouResponse
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/ous/{id} [get]
func (h *OUHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ou, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "OU not found")
		return
	}

	writeJSON(w, http.StatusOK, ouResponse{
		ID:        ou.ID,
		Name:      ou.Name,
		Slug:      ou.Slug,
		ParentID:  ou.ParentID,
		Path:      ou.Path,
		Depth:     ou.Depth,
		CreatedAt: ou.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: ou.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// Update godoc
// @Summary      Update an organizational unit
// @Description  Updates the name and slug of an existing organizational unit
// @Tags         organizational-units
// @Accept       json
// @Produce      json
// @Param        id path string true "OU UUID"
// @Param        body body updateOURequest true "Fields to update"
// @Success      200 {object} ouResponse
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/ous/{id} [put]
func (h *OUHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req updateOURequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Name == "" || req.Slug == "" {
		writeError(w, http.StatusBadRequest, "name and slug are required")
		return
	}

	ou, err := h.repo.Update(r.Context(), id, req.Name, req.Slug)
	if err != nil {
		writeError(w, http.StatusNotFound, "OU not found")
		return
	}

	writeJSON(w, http.StatusOK, ouResponse{
		ID:        ou.ID,
		Name:      ou.Name,
		Slug:      ou.Slug,
		ParentID:  ou.ParentID,
		Path:      ou.Path,
		Depth:     ou.Depth,
		CreatedAt: ou.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: ou.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// Delete godoc
// @Summary      Delete an organizational unit
// @Description  Deletes an organizational unit by ID
// @Tags         organizational-units
// @Accept       json
// @Produce      json
// @Param        id path string true "OU UUID"
// @Success      204 "No Content"
// @Failure      400 {object} map[string]string
// @Failure      409 {object} map[string]string
// @Router       /api/v1/ous/{id} [delete]
func (h *OUHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	if err := h.repo.Delete(r.Context(), id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ListChildren godoc
// @Summary      List children of an organizational unit
// @Description  Returns all direct child organizational units of a given OU
// @Tags         organizational-units
// @Accept       json
// @Produce      json
// @Param        id path string true "Parent OU UUID"
// @Success      200 {array} ouResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/ous/{id}/children [get]
func (h *OUHandler) ListChildren(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ous, err := h.repo.ListChildren(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := make([]ouResponse, len(ous))
	for i, ou := range ous {
		resp[i] = ouResponse{
			ID:        ou.ID,
			Name:      ou.Name,
			Slug:      ou.Slug,
			ParentID:  ou.ParentID,
			Path:      ou.Path,
			Depth:     ou.Depth,
			CreatedAt: ou.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			UpdatedAt: ou.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

