package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trashguy/simple-dms/internal/domain"
)

type ApprovalRepository struct {
	db *pgxpool.Pool
}

func NewApprovalRepository(db *pgxpool.Pool) *ApprovalRepository {
	return &ApprovalRepository{db: db}
}

func (r *ApprovalRepository) CreateRequest(ctx context.Context, req *domain.ApprovalRequest) error {
	req.ID = uuid.New()
	req.CreatedAt = time.Now()

	_, err := r.db.Exec(ctx, `
		INSERT INTO approval_requests (id, document_id, version_number, status, requested_by, comment, diff_from_ver, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		req.ID, req.DocumentID, req.VersionNumber, req.Status,
		req.RequestedBy, req.Comment, req.DiffFromVer, req.CreatedAt,
	)
	return err
}

func (r *ApprovalRepository) GetActiveByDocument(ctx context.Context, documentID uuid.UUID) (*domain.ApprovalRequest, error) {
	var req domain.ApprovalRequest
	err := r.db.QueryRow(ctx, `
		SELECT id, document_id, version_number, status, requested_by, comment, diff_from_ver, created_at
		FROM approval_requests
		WHERE document_id = $1 AND status = 'pending'
		ORDER BY created_at DESC
		LIMIT 1`, documentID,
	).Scan(&req.ID, &req.DocumentID, &req.VersionNumber, &req.Status,
		&req.RequestedBy, &req.Comment, &req.DiffFromVer, &req.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &req, nil
}

func (r *ApprovalRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.ApprovalRequest, error) {
	var req domain.ApprovalRequest
	err := r.db.QueryRow(ctx, `
		SELECT id, document_id, version_number, status, requested_by, comment, diff_from_ver, created_at
		FROM approval_requests WHERE id = $1`, id,
	).Scan(&req.ID, &req.DocumentID, &req.VersionNumber, &req.Status,
		&req.RequestedBy, &req.Comment, &req.DiffFromVer, &req.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &req, nil
}

func (r *ApprovalRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.ApprovalStatus) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE approval_requests SET status = $1 WHERE id = $2`, status, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("approval request not found")
	}
	return nil
}

func (r *ApprovalRepository) CreateVote(ctx context.Context, vote *domain.ApprovalVote) error {
	vote.ID = uuid.New()
	vote.CreatedAt = time.Now()

	_, err := r.db.Exec(ctx, `
		INSERT INTO approval_votes (id, approval_request_id, reviewer_id, decision, comment, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		vote.ID, vote.ApprovalRequestID, vote.ReviewerID,
		vote.Decision, vote.Comment, vote.CreatedAt,
	)
	return err
}

func (r *ApprovalRepository) CountVotes(ctx context.Context, requestID uuid.UUID) (approvals int, rejections int, err error) {
	rows, err := r.db.Query(ctx, `
		SELECT decision, COUNT(*) FROM approval_votes
		WHERE approval_request_id = $1
		GROUP BY decision`, requestID)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()

	for rows.Next() {
		var decision string
		var count int
		if err := rows.Scan(&decision, &count); err != nil {
			return 0, 0, err
		}
		switch decision {
		case "approved":
			approvals = count
		case "rejected":
			rejections = count
		}
	}
	return approvals, rejections, nil
}

func (r *ApprovalRepository) GetVotesByRequest(ctx context.Context, requestID uuid.UUID) ([]domain.ApprovalVote, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, approval_request_id, reviewer_id, decision, comment, created_at
		FROM approval_votes WHERE approval_request_id = $1
		ORDER BY created_at`, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var votes []domain.ApprovalVote
	for rows.Next() {
		var v domain.ApprovalVote
		if err := rows.Scan(&v.ID, &v.ApprovalRequestID, &v.ReviewerID,
			&v.Decision, &v.Comment, &v.CreatedAt); err != nil {
			return nil, err
		}
		votes = append(votes, v)
	}
	return votes, nil
}

func (r *ApprovalRepository) ListPendingForGroups(ctx context.Context, groups []string) ([]domain.ApprovalRequest, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT ar.id, ar.document_id, ar.version_number, ar.status,
			ar.requested_by, ar.comment, ar.diff_from_ver, ar.created_at
		FROM approval_requests ar
		JOIN documents d ON d.id = ar.document_id
		JOIN approval_rules rl ON rl.ou_id = d.ou_id AND rl.document_type = d.document_type
		WHERE ar.status = 'pending'
		AND rl.approver_group = ANY($1)
		ORDER BY ar.created_at DESC`, groups)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var reqs []domain.ApprovalRequest
	for rows.Next() {
		var req domain.ApprovalRequest
		if err := rows.Scan(&req.ID, &req.DocumentID, &req.VersionNumber, &req.Status,
			&req.RequestedBy, &req.Comment, &req.DiffFromVer, &req.CreatedAt); err != nil {
			return nil, err
		}
		reqs = append(reqs, req)
	}
	return reqs, nil
}

// GetRulesForDocument finds applicable approval rules for a document's OU and type
func (r *ApprovalRepository) GetRulesForDocument(ctx context.Context, ouID uuid.UUID, docType domain.DocumentType) ([]domain.ApprovalRule, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, ou_id, document_type, min_approvals, approver_group, created_at
		FROM approval_rules
		WHERE ou_id = $1 AND document_type = $2`, ouID, docType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []domain.ApprovalRule
	for rows.Next() {
		var rule domain.ApprovalRule
		if err := rows.Scan(&rule.ID, &rule.OUID, &rule.DocumentType,
			&rule.MinApprovals, &rule.ApproverGroup, &rule.CreatedAt); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

// Approval Rules CRUD

func (r *ApprovalRepository) CreateRule(ctx context.Context, rule *domain.ApprovalRule) error {
	rule.ID = uuid.New()
	rule.CreatedAt = time.Now()

	_, err := r.db.Exec(ctx, `
		INSERT INTO approval_rules (id, ou_id, document_type, min_approvals, approver_group, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		rule.ID, rule.OUID, rule.DocumentType, rule.MinApprovals, rule.ApproverGroup, rule.CreatedAt,
	)
	return err
}

func (r *ApprovalRepository) ListRules(ctx context.Context, ouID *uuid.UUID, docType *domain.DocumentType) ([]domain.ApprovalRule, error) {
	query := `SELECT id, ou_id, document_type, min_approvals, approver_group, created_at FROM approval_rules WHERE 1=1`
	args := []any{}
	argIdx := 1

	if ouID != nil {
		query += fmt.Sprintf(" AND ou_id = $%d", argIdx)
		args = append(args, *ouID)
		argIdx++
	}
	if docType != nil {
		query += fmt.Sprintf(" AND document_type = $%d", argIdx)
		args = append(args, *docType)
		argIdx++
	}
	query += " ORDER BY created_at"

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []domain.ApprovalRule
	for rows.Next() {
		var rule domain.ApprovalRule
		if err := rows.Scan(&rule.ID, &rule.OUID, &rule.DocumentType,
			&rule.MinApprovals, &rule.ApproverGroup, &rule.CreatedAt); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func (r *ApprovalRepository) UpdateRule(ctx context.Context, id uuid.UUID, minApprovals int, approverGroup string) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE approval_rules SET min_approvals = $1, approver_group = $2
		WHERE id = $3`, minApprovals, approverGroup, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("rule not found")
	}
	return nil
}

func (r *ApprovalRepository) DeleteRule(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM approval_rules WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("rule not found")
	}
	return nil
}
