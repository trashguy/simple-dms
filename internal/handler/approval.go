package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/middleware"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/service"
)

type ApprovalHandler struct {
	approvalSvc  *service.ApprovalService
	approvalRepo *repository.ApprovalRepository
}

func NewApprovalHandler(svc *service.ApprovalService, repo *repository.ApprovalRepository) *ApprovalHandler {
	return &ApprovalHandler{approvalSvc: svc, approvalRepo: repo}
}

func (h *ApprovalHandler) DocumentRoutes(r chi.Router) {
	r.Post("/{id}/submit-for-review", h.SubmitForReview)
	r.Get("/{id}/approval", h.GetApproval)
	r.Post("/{id}/approve", h.Approve)
	r.Post("/{id}/reject", h.Reject)
	r.Post("/{id}/cancel-review", h.CancelReview)
	r.Get("/{id}/diff", h.GetDiff)
}

func (h *ApprovalHandler) ApprovalRoutes(r chi.Router) {
	r.Get("/pending", h.ListPending)
}

func (h *ApprovalHandler) RuleRoutes(r chi.Router) {
	r.Post("/", h.CreateRule)
	r.Get("/", h.ListRules)
	r.Put("/{id}", h.UpdateRule)
	r.Delete("/{id}", h.DeleteRule)
}

// SubmitForReview godoc
// @Summary      Submit document for review
// @Description  Submits a draft document for approval review
// @Tags         approvals
// @Accept       json
// @Produce      json
// @Param        id path string true "Document UUID"
// @Success      200 {object} approvalResponse
// @Failure      400 {object} map[string]string
// @Router       /api/v1/documents/{id}/submit-for-review [post]
func (h *ApprovalHandler) SubmitForReview(w http.ResponseWriter, r *http.Request) {
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	user := middleware.UserFromContext(r.Context())
	userID := uuid.Nil
	if user != nil {
		userID = user.ID
	}

	req, err := h.approvalSvc.SubmitForReview(r.Context(), docID, userID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, approvalResponse{
		ID:            req.ID.String(),
		DocumentID:    req.DocumentID.String(),
		VersionNumber: req.VersionNumber,
		Status:        string(req.Status),
		RequestedBy:   req.RequestedBy.String(),
		DiffFromVer:   req.DiffFromVer,
		CreatedAt:     req.CreatedAt.Format(time.RFC3339),
	})
}

// GetApproval godoc
// @Summary      Get approval status
// @Description  Returns the active approval request and votes for a document
// @Tags         approvals
// @Accept       json
// @Produce      json
// @Param        id path string true "Document UUID"
// @Success      200 {object} approvalDetailResponse
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/documents/{id}/approval [get]
func (h *ApprovalHandler) GetApproval(w http.ResponseWriter, r *http.Request) {
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	req, votes, err := h.approvalSvc.GetApproval(r.Context(), docID)
	if err != nil {
		writeError(w, http.StatusNotFound, "no active approval request")
		return
	}

	voteResponses := make([]voteResponse, len(votes))
	for i, v := range votes {
		voteResponses[i] = voteResponse{
			ID:         v.ID.String(),
			ReviewerID: v.ReviewerID.String(),
			Decision:   v.Decision,
			Comment:    v.Comment,
			CreatedAt:  v.CreatedAt.Format(time.RFC3339),
		}
	}

	writeJSON(w, http.StatusOK, approvalDetailResponse{
		approvalResponse: approvalResponse{
			ID:            req.ID.String(),
			DocumentID:    req.DocumentID.String(),
			VersionNumber: req.VersionNumber,
			Status:        string(req.Status),
			RequestedBy:   req.RequestedBy.String(),
			DiffFromVer:   req.DiffFromVer,
			CreatedAt:     req.CreatedAt.Format(time.RFC3339),
		},
		Votes: voteResponses,
	})
}

// Approve godoc
// @Summary      Approve a document
// @Description  Casts an approval vote on a document under review
// @Tags         approvals
// @Accept       json
// @Produce      json
// @Param        id path string true "Document UUID"
// @Param        body body object false "Optional comment" SchemaExample({"comment": "Looks good"})
// @Success      200 {object} map[string]string
// @Failure      400 {object} map[string]string
// @Router       /api/v1/documents/{id}/approve [post]
func (h *ApprovalHandler) Approve(w http.ResponseWriter, r *http.Request) {
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	var body struct {
		Comment string `json:"comment"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	user := middleware.UserFromContext(r.Context())
	userID := uuid.Nil
	if user != nil {
		userID = user.ID
	}

	if err := h.approvalSvc.Vote(r.Context(), docID, userID, "approved", body.Comment); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "vote recorded"})
}

// Reject godoc
// @Summary      Reject a document
// @Description  Casts a rejection vote on a document under review
// @Tags         approvals
// @Accept       json
// @Produce      json
// @Param        id path string true "Document UUID"
// @Param        body body object true "Rejection comment" SchemaExample({"comment": "Needs revision"})
// @Success      200 {object} map[string]string
// @Failure      400 {object} map[string]string
// @Router       /api/v1/documents/{id}/reject [post]
func (h *ApprovalHandler) Reject(w http.ResponseWriter, r *http.Request) {
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	var body struct {
		Comment string `json:"comment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user := middleware.UserFromContext(r.Context())
	userID := uuid.Nil
	if user != nil {
		userID = user.ID
	}

	if err := h.approvalSvc.Vote(r.Context(), docID, userID, "rejected", body.Comment); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "document rejected"})
}

// CancelReview godoc
// @Summary      Cancel a review
// @Description  Cancels an active approval review for a document
// @Tags         approvals
// @Accept       json
// @Produce      json
// @Param        id path string true "Document UUID"
// @Success      200 {object} map[string]string
// @Failure      400 {object} map[string]string
// @Router       /api/v1/documents/{id}/cancel-review [post]
func (h *ApprovalHandler) CancelReview(w http.ResponseWriter, r *http.Request) {
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	user := middleware.UserFromContext(r.Context())
	userID := uuid.Nil
	if user != nil {
		userID = user.ID
	}

	if err := h.approvalSvc.CancelReview(r.Context(), docID, userID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "review canceled"})
}

// GetDiff godoc
// @Summary      Get document diff
// @Description  Computes a diff between two versions of a document
// @Tags         documents
// @Accept       json
// @Produce      json
// @Param        id path string true "Document UUID"
// @Param        from query int true "From version number"
// @Param        to query int true "To version number"
// @Success      200 {object} object
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/documents/{id}/diff [get]
func (h *ApprovalHandler) GetDiff(w http.ResponseWriter, r *http.Request) {
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid document id")
		return
	}

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")
	if fromStr == "" || toStr == "" {
		writeError(w, http.StatusBadRequest, "from and to version numbers required")
		return
	}

	from, err := strconv.Atoi(fromStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid from version")
		return
	}
	to, err := strconv.Atoi(toStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid to version")
		return
	}

	result, err := h.approvalSvc.ComputeDiff(r.Context(), docID, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// ListPending godoc
// @Summary      List pending approvals
// @Description  Returns all pending approval requests for the current user's groups
// @Tags         approvals
// @Accept       json
// @Produce      json
// @Success      200 {array} approvalResponse
// @Failure      500 {object} map[string]string
// @Router       /api/v1/approvals/pending [get]
func (h *ApprovalHandler) ListPending(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFromContext(r.Context())
	var groups []string
	if user != nil {
		groups = user.Groups
	}

	reqs, err := h.approvalSvc.ListPending(r.Context(), groups)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := make([]approvalResponse, len(reqs))
	for i, req := range reqs {
		resp[i] = approvalResponse{
			ID:            req.ID.String(),
			DocumentID:    req.DocumentID.String(),
			VersionNumber: req.VersionNumber,
			Status:        string(req.Status),
			RequestedBy:   req.RequestedBy.String(),
			DiffFromVer:   req.DiffFromVer,
			CreatedAt:     req.CreatedAt.Format(time.RFC3339),
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

// Approval Rules handlers

// CreateRule godoc
// @Summary      Create an approval rule
// @Description  Creates a new approval rule for an organizational unit and document type
// @Tags         approval-rules
// @Accept       json
// @Produce      json
// @Param        body body ruleCreateRequest true "Approval rule to create"
// @Success      201 {object} ruleResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/approval-rules [post]
func (h *ApprovalHandler) CreateRule(w http.ResponseWriter, r *http.Request) {
	var req ruleCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	ouID, err := uuid.Parse(req.OUID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid ou_id")
		return
	}

	rule := &domain.ApprovalRule{
		OUID:          ouID,
		DocumentType:  domain.DocumentType(req.DocumentType),
		MinApprovals:  req.MinApprovals,
		ApproverGroup: req.ApproverGroup,
	}

	if err := h.approvalRepo.CreateRule(r.Context(), rule); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, ruleResponse{
		ID:            rule.ID.String(),
		OUID:          rule.OUID.String(),
		DocumentType:  string(rule.DocumentType),
		MinApprovals:  rule.MinApprovals,
		ApproverGroup: rule.ApproverGroup,
		CreatedAt:     rule.CreatedAt.Format(time.RFC3339),
	})
}

// ListRules godoc
// @Summary      List approval rules
// @Description  Returns approval rules, optionally filtered by OU and document type
// @Tags         approval-rules
// @Accept       json
// @Produce      json
// @Param        ou_id query string false "Filter by organizational unit UUID"
// @Param        type query string false "Filter by document type"
// @Success      200 {array} ruleResponse
// @Failure      400 {object} map[string]string
// @Failure      500 {object} map[string]string
// @Router       /api/v1/approval-rules [get]
func (h *ApprovalHandler) ListRules(w http.ResponseWriter, r *http.Request) {
	var ouID *uuid.UUID
	var docType *domain.DocumentType

	if s := r.URL.Query().Get("ou_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid ou_id")
			return
		}
		ouID = &id
	}
	if s := r.URL.Query().Get("type"); s != "" {
		dt := domain.DocumentType(s)
		docType = &dt
	}

	rules, err := h.approvalRepo.ListRules(r.Context(), ouID, docType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := make([]ruleResponse, len(rules))
	for i, rule := range rules {
		resp[i] = ruleResponse{
			ID:            rule.ID.String(),
			OUID:          rule.OUID.String(),
			DocumentType:  string(rule.DocumentType),
			MinApprovals:  rule.MinApprovals,
			ApproverGroup: rule.ApproverGroup,
			CreatedAt:     rule.CreatedAt.Format(time.RFC3339),
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

// UpdateRule godoc
// @Summary      Update an approval rule
// @Description  Updates the min_approvals and approver_group of an existing approval rule
// @Tags         approval-rules
// @Accept       json
// @Produce      json
// @Param        id path string true "Approval rule UUID"
// @Param        body body object true "Fields to update" SchemaExample({"min_approvals": 2, "approver_group": "admins"})
// @Success      200 {object} map[string]string
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/approval-rules/{id} [put]
func (h *ApprovalHandler) UpdateRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req struct {
		MinApprovals  int    `json:"min_approvals"`
		ApproverGroup string `json:"approver_group"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := h.approvalRepo.UpdateRule(r.Context(), id, req.MinApprovals, req.ApproverGroup); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// DeleteRule godoc
// @Summary      Delete an approval rule
// @Description  Deletes an approval rule by ID
// @Tags         approval-rules
// @Accept       json
// @Produce      json
// @Param        id path string true "Approval rule UUID"
// @Success      204 "No Content"
// @Failure      400 {object} map[string]string
// @Failure      404 {object} map[string]string
// @Router       /api/v1/approval-rules/{id} [delete]
func (h *ApprovalHandler) DeleteRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	if err := h.approvalRepo.DeleteRule(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// DTOs

type approvalResponse struct {
	ID            string `json:"id"`
	DocumentID    string `json:"document_id"`
	VersionNumber int    `json:"version_number"`
	Status        string `json:"status"`
	RequestedBy   string `json:"requested_by"`
	DiffFromVer   *int   `json:"diff_from_ver,omitempty"`
	CreatedAt     string `json:"created_at"`
}

type approvalDetailResponse struct {
	approvalResponse
	Votes []voteResponse `json:"votes"`
}

type voteResponse struct {
	ID         string `json:"id"`
	ReviewerID string `json:"reviewer_id"`
	Decision   string `json:"decision"`
	Comment    string `json:"comment"`
	CreatedAt  string `json:"created_at"`
}

type ruleCreateRequest struct {
	OUID          string `json:"ou_id"`
	DocumentType  string `json:"document_type"`
	MinApprovals  int    `json:"min_approvals"`
	ApproverGroup string `json:"approver_group"`
}

type ruleResponse struct {
	ID            string `json:"id"`
	OUID          string `json:"ou_id"`
	DocumentType  string `json:"document_type"`
	MinApprovals  int    `json:"min_approvals"`
	ApproverGroup string `json:"approver_group"`
	CreatedAt     string `json:"created_at"`
}
