package ui

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *Handler) OUBrowser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	allOUs, err := h.ouRepo.List(ctx)
	if err != nil {
		h.logger.Error("failed to list OUs", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Build a set of IDs that have children
	hasChildrenSet := make(map[uuid.UUID]bool)
	for _, ou := range allOUs {
		if ou.ParentID != nil {
			hasChildrenSet[*ou.ParentID] = true
		}
	}

	// Filter root nodes (depth=0)
	var rootNodes []OUTreeNode
	for _, ou := range allOUs {
		if ou.Depth == 0 {
			rootNodes = append(rootNodes, OUTreeNode{
				ID:          ou.ID.String(),
				Name:        ou.Name,
				Slug:        ou.Slug,
				Path:        ou.Path,
				Depth:       ou.Depth,
				HasChildren: hasChildrenSet[ou.ID],
			})
		}
	}

	// Build parent OU options for the create form
	var parentOUs []OUOption
	for _, ou := range allOUs {
		parentOUs = append(parentOUs, OUOption{
			ID:   ou.ID.String(),
			Name: ou.Name,
			Path: ou.Path,
		})
	}

	data := struct {
		Tree      OUTreeData
		ParentOUs []OUOption
	}{
		Tree:      OUTreeData{OUs: rootNodes},
		ParentOUs: parentOUs,
	}

	h.renderer.Render(w, "ous/tree", pageData(r, "Organizational Units", "ous", data))
}

func (h *Handler) OUCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	name := r.FormValue("name")
	slug := r.FormValue("slug")
	parentIDStr := r.FormValue("parent_id")

	var parentID *uuid.UUID
	if parentIDStr != "" {
		parsed, err := uuid.Parse(parentIDStr)
		if err != nil {
			http.Error(w, "Invalid parent ID", http.StatusBadRequest)
			return
		}
		parentID = &parsed
	}

	_, err := h.ouRepo.Create(ctx, name, slug, parentID)
	if err != nil {
		h.logger.Error("failed to create OU", "error", err)
		http.Error(w, "Failed to create OU", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/ous", http.StatusSeeOther)
}

func (h *Handler) OUChildren(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid OU ID", http.StatusBadRequest)
		return
	}

	children, err := h.ouRepo.ListChildren(ctx, id)
	if err != nil {
		h.logger.Error("failed to list OU children", "error", err)
		http.Error(w, "Failed to load children", http.StatusInternalServerError)
		return
	}

	// Check which children have their own children
	var childNodes []OUTreeNode
	for _, ou := range children {
		grandchildren, _ := h.ouRepo.ListChildren(ctx, ou.ID)
		childNodes = append(childNodes, OUTreeNode{
			ID:          ou.ID.String(),
			Name:        ou.Name,
			Slug:        ou.Slug,
			Path:        ou.Path,
			Depth:       ou.Depth,
			HasChildren: len(grandchildren) > 0,
		})
	}

	h.renderer.RenderFragment(w, "ou_children", childNodes)
}

func (h *Handler) OUUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid OU ID", http.StatusBadRequest)
		return
	}

	name := r.FormValue("name")
	slug := r.FormValue("slug")

	_, err = h.ouRepo.Update(ctx, id, name, slug)
	if err != nil {
		h.logger.Error("failed to update OU", "error", err)
		http.Error(w, "Failed to update OU", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/ous", http.StatusSeeOther)
}

func (h *Handler) OUDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid OU ID", http.StatusBadRequest)
		return
	}

	err = h.ouRepo.Delete(ctx, id)
	if err != nil {
		h.logger.Error("failed to delete OU", "error", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusOK)
}
