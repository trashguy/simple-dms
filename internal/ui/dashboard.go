package ui

import (
	"net/http"

	"github.com/trashguy/simple-dms/internal/middleware"
	"github.com/trashguy/simple-dms/internal/repository"
)

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := middleware.UserFromContext(ctx)

	// Get all documents to count totals by status
	allDocs, err := h.docSvc.List(ctx, repository.DocumentFilter{PerPage: 10000})
	if err != nil {
		h.logger.Error("failed to list documents for dashboard", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var stats DashboardStats
	stats.TotalDocuments = len(allDocs)
	for _, doc := range allDocs {
		switch string(doc.Status) {
		case "draft":
			stats.Draft++
		case "in_review":
			stats.PendingApprovals++
		case "approved":
			stats.Approved++
		}
	}

	// List pending approvals for current user's groups
	var pendingApprovals []ApprovalRow
	if user != nil && len(user.Groups) > 0 {
		pending, err := h.approvalSvc.ListPending(ctx, user.Groups)
		if err != nil {
			h.logger.Error("failed to list pending approvals", "error", err)
		} else {
			for _, req := range pending {
				doc, err := h.docSvc.GetByID(ctx, req.DocumentID)
				if err != nil {
					continue
				}
				pendingApprovals = append(pendingApprovals, ApprovalRow{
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
		}
	}

	// Get recent docs (page 1, per_page 5)
	recentDocs, err := h.docSvc.List(ctx, repository.DocumentFilter{Page: 1, PerPage: 5})
	if err != nil {
		h.logger.Error("failed to list recent documents", "error", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var recentRows []DocumentRow
	for _, doc := range recentDocs {
		recentRows = append(recentRows, DocumentRow{
			ID:             doc.ID.String(),
			DocumentNumber: doc.DocumentNumber,
			Title:          doc.Title,
			Type:           string(doc.Type),
			Status:         string(doc.Status),
			UpdatedAt:      doc.UpdatedAt.Format("Jan 2, 2006"),
		})
	}

	data := DashboardData{
		Stats:            stats,
		RecentDocs:       recentRows,
		PendingApprovals: pendingApprovals,
	}

	h.renderer.Render(w, "dashboard", pageData(r, "Dashboard", "dashboard", data))
}
