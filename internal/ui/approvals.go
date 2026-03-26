package ui

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/middleware"
)

func (h *Handler) ApprovalList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	pending, err := h.approvalSvc.ListPending(ctx, user.Groups)
	if err != nil {
		h.logger.Error("failed to list pending approvals", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var rows []ApprovalRow
	for _, req := range pending {
		doc, err := h.docSvc.GetByID(ctx, req.DocumentID)
		if err != nil {
			h.logger.Error("failed to get document for approval", "error", err, "document_id", req.DocumentID)
			continue
		}

		rows = append(rows, ApprovalRow{
			ID:             req.ID.String(),
			DocumentID:     req.DocumentID.String(),
			DocumentTitle:  doc.Title,
			DocumentNumber: doc.DocumentNumber,
			DocumentType:   string(doc.Type),
			VersionNumber:  req.VersionNumber,
			RequestedBy:    req.RequestedBy.String(),
			CreatedAt:      req.CreatedAt.Format("Jan 2, 2006"),
		})
	}

	data := struct {
		Approvals []ApprovalRow
	}{Approvals: rows}
	h.renderer.Render(w, "approvals/list", pageData(r, "Pending Approvals", "approvals", data))
}

func (h *Handler) ApprovalReview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "Invalid document ID", http.StatusBadRequest)
		return
	}

	approval, _, err := h.approvalSvc.GetApproval(ctx, docID)
	if err != nil {
		h.logger.Error("failed to get approval", "error", err)
		http.Error(w, "Approval not found", http.StatusNotFound)
		return
	}

	doc, err := h.docSvc.GetByID(ctx, docID)
	if err != nil {
		h.logger.Error("failed to get document", "error", err)
		http.Error(w, "Document not found", http.StatusNotFound)
		return
	}

	content, err := h.docSvc.GetContent(ctx, docID)
	if err != nil {
		h.logger.Error("failed to get document content", "error", err)
		http.Error(w, "Failed to load content", http.StatusInternalServerError)
		return
	}

	approvalRow := ApprovalRow{
		ID:             approval.ID.String(),
		DocumentID:     approval.DocumentID.String(),
		DocumentTitle:  doc.Title,
		DocumentNumber: doc.DocumentNumber,
		DocumentType:   string(doc.Type),
		VersionNumber:  approval.VersionNumber,
		RequestedBy:    approval.RequestedBy.String(),
		CreatedAt:      approval.CreatedAt.Format("Jan 2, 2006"),
	}

	docRow := DocumentRow{
		ID:             doc.ID.String(),
		DocumentNumber: doc.DocumentNumber,
		Title:          doc.Title,
		Type:           string(doc.Type),
		Status:         string(doc.Status),
		CreatedBy:      doc.CreatedBy.String(),
		UpdatedAt:      doc.UpdatedAt.Format("Jan 2, 2006"),
	}

	data := ApprovalReviewData{
		Approval: approvalRow,
		Document: docRow,
		Content:  content,
	}

	// Compute diff if DiffFromVer is set
	if approval.DiffFromVer != nil {
		diffResult, err := h.approvalSvc.ComputeDiff(ctx, docID, *approval.DiffFromVer, approval.VersionNumber)
		if err != nil {
			h.logger.Error("failed to compute diff", "error", err)
		} else {
			data.Diff = convertDiff(diffResult)
			data.HasDiff = true
		}
	}

	h.renderer.Render(w, "approvals/review", pageData(r, "Review: "+doc.Title, "approvals", data))
}
