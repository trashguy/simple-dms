package ui

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/middleware"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/service"
)

func (h *Handler) DocumentList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	q := r.URL.Query().Get("q")
	ouIDStr := r.URL.Query().Get("ou_id")
	docType := r.URL.Query().Get("type")
	status := r.URL.Query().Get("status")
	pageStr := r.URL.Query().Get("page")
	perPageStr := r.URL.Query().Get("per_page")

	page, _ := strconv.Atoi(pageStr)
	if page <= 0 {
		page = 1
	}
	perPage, _ := strconv.Atoi(perPageStr)
	if perPage <= 0 {
		perPage = 20
	}

	filter := repository.DocumentFilter{
		Query:   q,
		Page:    page,
		PerPage: perPage,
	}

	if ouIDStr != "" {
		ouID, err := uuid.Parse(ouIDStr)
		if err == nil {
			filter.OUID = &ouID
		}
	}
	if docType != "" {
		dt := domain.DocumentType(docType)
		filter.Type = &dt
	}
	if status != "" {
		ds := domain.DocumentStatus(status)
		filter.Status = &ds
	}

	docs, err := h.docSvc.List(ctx, filter)
	if err != nil {
		h.logger.Error("failed to list documents", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var rows []DocumentRow
	for _, doc := range docs {
		rows = append(rows, DocumentRow{
			ID:             doc.ID.String(),
			DocumentNumber: doc.DocumentNumber,
			Title:          doc.Title,
			Type:           string(doc.Type),
			Status:         string(doc.Status),
			CreatedBy:      doc.CreatedBy.String(),
			UpdatedAt:      doc.UpdatedAt.Format("Jan 2, 2006"),
		})
	}

	// Load OUs for filter dropdown
	ous, err := h.ouRepo.List(ctx)
	if err != nil {
		h.logger.Error("failed to list OUs for filter", "error", err)
	}
	var ouOptions []OUOption
	for _, ou := range ous {
		ouOptions = append(ouOptions, OUOption{
			ID:   ou.ID.String(),
			Name: ou.Name,
			Path: ou.Path,
		})
	}

	data := DocumentListData{
		Documents:      rows,
		OUs:            ouOptions,
		Query:          q,
		SelectedOU:     ouIDStr,
		SelectedType:   docType,
		SelectedStatus: status,
		Page:           page,
		Pagination: &PaginationData{
			Page:       page,
			TotalPages: 1,
			BaseURL:    "/documents",
		},
	}

	if isHTMX(r) {
		h.renderer.RenderFragment(w, "document_table_rows", data)
		return
	}

	h.renderer.Render(w, "documents/list", pageData(r, "Documents", "documents", data))
}

func (h *Handler) DocumentView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid document ID", http.StatusBadRequest)
		return
	}

	doc, err := h.docSvc.GetByID(ctx, id)
	if err != nil {
		h.logger.Error("failed to get document", "error", err)
		http.Error(w, "Document not found", http.StatusNotFound)
		return
	}

	content, err := h.docSvc.GetContent(ctx, id)
	if err != nil {
		h.logger.Error("failed to get document content", "error", err)
		http.Error(w, "Failed to load content", http.StatusInternalServerError)
		return
	}

	versions, err := h.versionRepo.ListByDocument(ctx, id)
	if err != nil {
		h.logger.Error("failed to list versions", "error", err)
	}

	var versionRows []VersionRow
	for _, v := range versions {
		versionRows = append(versionRows, VersionRow{
			Number:     v.VersionNumber,
			ChangeNote: v.ChangeNote,
			CreatedBy:  v.CreatedBy.String(),
			CreatedAt:  v.CreatedAt.Format("Jan 2, 2006 15:04"),
			SizeBytes:  v.SizeBytes,
		})
	}

	canEdit := doc.Status == domain.DocumentStatusDraft
	canSubmit := doc.Status == domain.DocumentStatusDraft && user != nil && doc.CreatedBy == user.ID
	canApprove := doc.Status == domain.DocumentStatusInReview

	data := DocumentViewData{
		Document: DocumentRow{
			ID:             doc.ID.String(),
			DocumentNumber: doc.DocumentNumber,
			Title:          doc.Title,
			Type:           string(doc.Type),
			Status:         string(doc.Status),
			CreatedBy:      doc.CreatedBy.String(),
			UpdatedAt:      doc.UpdatedAt.Format("Jan 2, 2006"),
		},
		Content:    content,
		Versions:   versionRows,
		CanEdit:    canEdit,
		CanSubmit:  canSubmit,
		CanApprove: canApprove,
	}

	h.renderer.Render(w, "documents/view", pageData(r, doc.Title, "documents", data))
}

func (h *Handler) DocumentCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	ous, err := h.ouRepo.List(ctx)
	if err != nil {
		h.logger.Error("failed to list OUs", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var ouOptions []OUOption
	for _, ou := range ous {
		ouOptions = append(ouOptions, OUOption{
			ID:   ou.ID.String(),
			Name: ou.Name,
			Path: ou.Path,
		})
	}

	templates, err := h.templateSvc.List(ctx, nil)
	if err != nil {
		h.logger.Error("failed to list templates", "error", err)
	}

	var templateOptions []TemplateOption
	for _, t := range templates {
		templateOptions = append(templateOptions, TemplateOption{
			ID:   t.ID.String(),
			Name: t.Name,
			Type: string(t.DocumentType),
		})
	}

	data := DocumentFormData{
		IsEdit:    false,
		OUs:       ouOptions,
		Templates: templateOptions,
	}

	h.renderer.Render(w, "documents/form", pageData(r, "New Document", "documents", data))
}

func (h *Handler) DocumentStore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	title := r.FormValue("title")
	docType := r.FormValue("type")
	ouIDStr := r.FormValue("ou_id")
	content := r.FormValue("content")

	ouID, err := uuid.Parse(ouIDStr)
	if err != nil {
		http.Error(w, "Invalid OU ID", http.StatusBadRequest)
		return
	}

	// Fetch OU slug for document number generation
	ou, err := h.ouRepo.GetByID(ctx, ouID)
	if err != nil {
		h.logger.Error("failed to get OU", "error", err)
		http.Error(w, "Invalid OU", http.StatusBadRequest)
		return
	}

	input := service.CreateDocumentInput{
		Title:     title,
		Type:      domain.DocumentType(docType),
		OUID:      ouID,
		Content:   content,
		CreatedBy: user.ID,
		OUSlug:    ou.Slug,
	}

	doc, err := h.docSvc.Create(ctx, input)
	if err != nil {
		h.logger.Error("failed to create document", "error", err)
		http.Error(w, "Failed to create document", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/documents/%s", doc.ID.String()), http.StatusSeeOther)
}

func (h *Handler) DocumentEdit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid document ID", http.StatusBadRequest)
		return
	}

	doc, err := h.docSvc.GetByID(ctx, id)
	if err != nil {
		h.logger.Error("failed to get document", "error", err)
		http.Error(w, "Document not found", http.StatusNotFound)
		return
	}

	content, err := h.docSvc.GetContent(ctx, id)
	if err != nil {
		h.logger.Error("failed to get document content", "error", err)
		http.Error(w, "Failed to load content", http.StatusInternalServerError)
		return
	}

	ous, err := h.ouRepo.List(ctx)
	if err != nil {
		h.logger.Error("failed to list OUs", "error", err)
	}

	var ouOptions []OUOption
	for _, ou := range ous {
		ouOptions = append(ouOptions, OUOption{
			ID:   ou.ID.String(),
			Name: ou.Name,
			Path: ou.Path,
		})
	}

	docRow := DocumentRow{
		ID:             doc.ID.String(),
		DocumentNumber: doc.DocumentNumber,
		Title:          doc.Title,
		Type:           string(doc.Type),
		Status:         string(doc.Status),
	}

	data := DocumentFormData{
		IsEdit:   true,
		Document: &docRow,
		Content:  content,
		OUs:      ouOptions,
	}

	h.renderer.Render(w, "documents/form", pageData(r, "Edit: "+doc.Title, "documents", data))
}

func (h *Handler) DocumentUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid document ID", http.StatusBadRequest)
		return
	}

	content := r.FormValue("content")
	changeNote := r.FormValue("change_note")

	_, err = h.docSvc.UpdateContent(ctx, id, content, changeNote, user.ID)
	if err != nil {
		h.logger.Error("failed to update document", "error", err)
		http.Error(w, "Failed to update document", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/documents/%s", id.String()), http.StatusSeeOther)
}

func (h *Handler) DocumentSubmitForReview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid document ID", http.StatusBadRequest)
		return
	}

	_, err = h.approvalSvc.SubmitForReview(ctx, id, user.ID)
	if err != nil {
		h.logger.Error("failed to submit for review", "error", err)
		http.Error(w, "Failed to submit for review", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/documents/%s", id.String()), http.StatusSeeOther)
}

func (h *Handler) DocumentApprove(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid document ID", http.StatusBadRequest)
		return
	}

	comment := r.FormValue("comment")

	err = h.approvalSvc.Vote(ctx, id, user.ID, "approved", comment)
	if err != nil {
		h.logger.Error("failed to approve document", "error", err)
		http.Error(w, "Failed to approve", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/documents/%s", id.String()), http.StatusSeeOther)
}

func (h *Handler) DocumentReject(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid document ID", http.StatusBadRequest)
		return
	}

	comment := r.FormValue("comment")

	err = h.approvalSvc.Vote(ctx, id, user.ID, "rejected", comment)
	if err != nil {
		h.logger.Error("failed to reject document", "error", err)
		http.Error(w, "Failed to reject", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/documents/%s", id.String()), http.StatusSeeOther)
}

func (h *Handler) DocumentDiffView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid document ID", http.StatusBadRequest)
		return
	}

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	fromVer, err := strconv.Atoi(fromStr)
	if err != nil {
		http.Error(w, "Invalid 'from' version", http.StatusBadRequest)
		return
	}

	toVer, err := strconv.Atoi(toStr)
	if err != nil {
		http.Error(w, "Invalid 'to' version", http.StatusBadRequest)
		return
	}

	result, err := h.approvalSvc.ComputeDiff(ctx, id, fromVer, toVer)
	if err != nil {
		h.logger.Error("failed to compute diff", "error", err)
		http.Error(w, "Failed to compute diff", http.StatusInternalServerError)
		return
	}

	diffData := convertDiff(result)

	h.renderer.RenderFragment(w, "diff_content", diffData)
}

func (h *Handler) DocumentVersionsPanel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid document ID", http.StatusBadRequest)
		return
	}

	versions, err := h.versionRepo.ListByDocument(ctx, id)
	if err != nil {
		h.logger.Error("failed to list versions", "error", err)
		http.Error(w, "Failed to load versions", http.StatusInternalServerError)
		return
	}

	var versionRows []VersionRow
	for _, v := range versions {
		versionRows = append(versionRows, VersionRow{
			Number:     v.VersionNumber,
			ChangeNote: v.ChangeNote,
			CreatedBy:  v.CreatedBy.String(),
			CreatedAt:  v.CreatedAt.Format("Jan 2, 2006 15:04"),
			SizeBytes:  v.SizeBytes,
		})
	}

	h.renderer.RenderFragment(w, "version_history", versionRows)
}

func (h *Handler) PreviewMarkdown(w http.ResponseWriter, r *http.Request) {
	content := r.FormValue("content")

	h.renderer.RenderFragment(w, "markdown_preview", struct{ Content string }{Content: content})
}
