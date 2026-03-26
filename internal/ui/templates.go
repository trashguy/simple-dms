package ui

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/middleware"
	"github.com/trashguy/simple-dms/internal/service"
)

func (h *Handler) TemplateList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	templates, err := h.templateSvc.List(ctx, nil)
	if err != nil {
		h.logger.Error("failed to list templates", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var rows []TemplateRow
	for _, t := range templates {
		rows = append(rows, TemplateRow{
			ID:           t.ID.String(),
			Name:         t.Name,
			DocumentType: string(t.DocumentType),
			Version:      t.Version,
			IsDefault:    t.IsDefault,
			CreatedAt:    t.CreatedAt.Format("Jan 2, 2006"),
		})
	}

	data := TemplateListData{
		Templates: rows,
	}

	h.renderer.Render(w, "templates/list", pageData(r, "Templates", "templates", data))
}

func (h *Handler) TemplateCreatePage(w http.ResponseWriter, r *http.Request) {
	data := TemplateFormData{
		IsEdit: false,
	}

	h.renderer.Render(w, "templates/form", pageData(r, "New Template", "templates", data))
}

func (h *Handler) TemplateStore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	name := r.FormValue("name")
	docType := r.FormValue("document_type")
	content := r.FormValue("content")
	isDefault := r.FormValue("is_default") == "on"

	input := service.CreateTemplateInput{
		Name:         name,
		DocumentType: domain.DocumentType(docType),
		Content:      content,
		IsDefault:    isDefault,
		CreatedBy:    user.ID,
	}

	_, err := h.templateSvc.Create(ctx, input)
	if err != nil {
		h.logger.Error("failed to create template", "error", err)
		http.Error(w, "Failed to create template", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/templates", http.StatusSeeOther)
}

func (h *Handler) TemplateEdit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid template ID", http.StatusBadRequest)
		return
	}

	tmpl, err := h.templateSvc.GetByID(ctx, id)
	if err != nil {
		h.logger.Error("failed to get template", "error", err)
		http.Error(w, "Template not found", http.StatusNotFound)
		return
	}

	content, err := h.templateSvc.GetContent(ctx, id)
	if err != nil {
		h.logger.Error("failed to get template content", "error", err)
		http.Error(w, "Failed to load content", http.StatusInternalServerError)
		return
	}

	row := TemplateRow{
		ID:           tmpl.ID.String(),
		Name:         tmpl.Name,
		DocumentType: string(tmpl.DocumentType),
		Version:      tmpl.Version,
		IsDefault:    tmpl.IsDefault,
		CreatedAt:    tmpl.CreatedAt.Format("Jan 2, 2006"),
	}

	data := TemplateFormData{
		IsEdit:   true,
		Template: &row,
		Content:  content,
	}

	h.renderer.Render(w, "templates/form", pageData(r, fmt.Sprintf("Edit: %s", tmpl.Name), "templates", data))
}

func (h *Handler) TemplateUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid template ID", http.StatusBadRequest)
		return
	}

	name := r.FormValue("name")
	content := r.FormValue("content")
	isDefault := r.FormValue("is_default") == "on"

	input := service.UpdateTemplateInput{
		Name:      &name,
		Content:   &content,
		IsDefault: &isDefault,
	}

	_, err = h.templateSvc.Update(ctx, id, input)
	if err != nil {
		h.logger.Error("failed to update template", "error", err)
		http.Error(w, "Failed to update template", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/templates", http.StatusSeeOther)
}

func (h *Handler) TemplateDeleteAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid template ID", http.StatusBadRequest)
		return
	}

	err = h.templateSvc.Delete(ctx, id)
	if err != nil {
		h.logger.Error("failed to delete template", "error", err)
		http.Error(w, "Failed to delete template", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}
