package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/storage"
	"github.com/trashguy/simple-dms/pkg/diff"
)

type ApprovalService struct {
	approvalRepo *repository.ApprovalRepository
	docRepo      *repository.DocumentRepository
	versionRepo  *repository.VersionRepository
	storage      storage.Storage
}

func NewApprovalService(
	approvalRepo *repository.ApprovalRepository,
	docRepo *repository.DocumentRepository,
	versionRepo *repository.VersionRepository,
	store storage.Storage,
) *ApprovalService {
	return &ApprovalService{
		approvalRepo: approvalRepo,
		docRepo:      docRepo,
		versionRepo:  versionRepo,
		storage:      store,
	}
}

func (s *ApprovalService) SubmitForReview(ctx context.Context, documentID uuid.UUID, userID uuid.UUID) (*domain.ApprovalRequest, error) {
	doc, err := s.docRepo.GetByID(ctx, documentID)
	if err != nil {
		return nil, fmt.Errorf("document not found: %w", err)
	}

	if doc.Status != domain.DocumentStatusDraft {
		return nil, fmt.Errorf("document must be in draft status to submit for review (current: %s)", doc.Status)
	}

	// Find the last approved version for diff baseline
	var diffFromVer *int
	versions, err := s.versionRepo.ListByDocument(ctx, documentID)
	if err == nil && len(versions) > 1 {
		// Look for the version that was last approved (current_version - 1 as a heuristic)
		prev := doc.CurrentVersion - 1
		if prev > 0 {
			diffFromVer = &prev
		}
	}

	req := &domain.ApprovalRequest{
		DocumentID:    documentID,
		VersionNumber: doc.CurrentVersion,
		Status:        domain.ApprovalStatusPending,
		RequestedBy:   userID,
		DiffFromVer:   diffFromVer,
	}

	if err := s.approvalRepo.CreateRequest(ctx, req); err != nil {
		return nil, fmt.Errorf("creating approval request: %w", err)
	}

	if err := s.docRepo.UpdateStatus(ctx, documentID, domain.DocumentStatusInReview); err != nil {
		return nil, fmt.Errorf("updating document status: %w", err)
	}

	return req, nil
}

func (s *ApprovalService) Vote(ctx context.Context, documentID uuid.UUID, reviewerID uuid.UUID, decision string, comment string) error {
	req, err := s.approvalRepo.GetActiveByDocument(ctx, documentID)
	if err != nil {
		return fmt.Errorf("no active approval request: %w", err)
	}

	vote := &domain.ApprovalVote{
		ApprovalRequestID: req.ID,
		ReviewerID:        reviewerID,
		Decision:          decision,
		Comment:           comment,
	}

	if err := s.approvalRepo.CreateVote(ctx, vote); err != nil {
		return fmt.Errorf("creating vote: %w", err)
	}

	if decision == "rejected" {
		if err := s.approvalRepo.UpdateStatus(ctx, req.ID, domain.ApprovalStatusRejected); err != nil {
			return err
		}
		return s.docRepo.UpdateStatus(ctx, documentID, domain.DocumentStatusDraft)
	}

	// Check if we have enough approvals
	doc, err := s.docRepo.GetByID(ctx, documentID)
	if err != nil {
		return err
	}

	rules, err := s.approvalRepo.GetRulesForDocument(ctx, doc.OUID, doc.Type)
	if err != nil {
		return err
	}

	minApprovals := 1 // default
	for _, rule := range rules {
		if rule.MinApprovals > minApprovals {
			minApprovals = rule.MinApprovals
		}
	}

	approvals, _, err := s.approvalRepo.CountVotes(ctx, req.ID)
	if err != nil {
		return err
	}

	if approvals >= minApprovals {
		if err := s.approvalRepo.UpdateStatus(ctx, req.ID, domain.ApprovalStatusApproved); err != nil {
			return err
		}
		return s.docRepo.UpdateStatus(ctx, documentID, domain.DocumentStatusApproved)
	}

	return nil
}

func (s *ApprovalService) CancelReview(ctx context.Context, documentID uuid.UUID, userID uuid.UUID) error {
	req, err := s.approvalRepo.GetActiveByDocument(ctx, documentID)
	if err != nil {
		return fmt.Errorf("no active approval request: %w", err)
	}

	if req.RequestedBy != userID {
		return fmt.Errorf("only the requester can cancel a review")
	}

	if err := s.approvalRepo.UpdateStatus(ctx, req.ID, domain.ApprovalStatusCanceled); err != nil {
		return err
	}

	return s.docRepo.UpdateStatus(ctx, documentID, domain.DocumentStatusDraft)
}

func (s *ApprovalService) GetApproval(ctx context.Context, documentID uuid.UUID) (*domain.ApprovalRequest, []domain.ApprovalVote, error) {
	req, err := s.approvalRepo.GetActiveByDocument(ctx, documentID)
	if err != nil {
		return nil, nil, err
	}

	votes, err := s.approvalRepo.GetVotesByRequest(ctx, req.ID)
	if err != nil {
		return nil, nil, err
	}

	return req, votes, nil
}

func (s *ApprovalService) ListPending(ctx context.Context, groups []string) ([]domain.ApprovalRequest, error) {
	return s.approvalRepo.ListPendingForGroups(ctx, groups)
}

type DiffResult struct {
	DocumentID  uuid.UUID   `json:"document_id"`
	FromVersion int         `json:"from_version"`
	ToVersion   int         `json:"to_version"`
	Diff        diff.Result `json:"diff"`
}

func (s *ApprovalService) ComputeDiff(ctx context.Context, documentID uuid.UUID, fromVer, toVer int) (*DiffResult, error) {
	oldVersion, err := s.versionRepo.GetByDocumentAndNumber(ctx, documentID, fromVer)
	if err != nil {
		return nil, fmt.Errorf("version %d not found: %w", fromVer, err)
	}

	newVersion, err := s.versionRepo.GetByDocumentAndNumber(ctx, documentID, toVer)
	if err != nil {
		return nil, fmt.Errorf("version %d not found: %w", toVer, err)
	}

	oldContent, err := readS3Content(ctx, s.storage, oldVersion.S3Key)
	if err != nil {
		return nil, fmt.Errorf("reading old version: %w", err)
	}

	newContent, err := readS3Content(ctx, s.storage, newVersion.S3Key)
	if err != nil {
		return nil, fmt.Errorf("reading new version: %w", err)
	}

	d := diff.Compute(oldContent, newContent)

	return &DiffResult{
		DocumentID:  documentID,
		FromVersion: fromVer,
		ToVersion:   toVer,
		Diff:        d,
	}, nil
}

func readS3Content(ctx context.Context, store storage.Storage, s3Key string) (string, error) {
	reader, err := store.GetDocument(ctx, s3Key)
	if err != nil {
		return "", err
	}
	defer reader.Close()

	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := reader.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			break
		}
	}
	return string(buf), nil
}
