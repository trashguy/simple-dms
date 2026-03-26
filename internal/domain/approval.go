package domain

import (
	"time"

	"github.com/google/uuid"
)

type ApprovalStatus string

const (
	ApprovalStatusPending  ApprovalStatus = "pending"
	ApprovalStatusApproved ApprovalStatus = "approved"
	ApprovalStatusRejected ApprovalStatus = "rejected"
	ApprovalStatusCanceled ApprovalStatus = "canceled"
)

type ApprovalRequest struct {
	ID            uuid.UUID
	DocumentID    uuid.UUID
	VersionNumber int
	Status        ApprovalStatus
	RequestedBy   uuid.UUID
	Comment       string
	DiffFromVer   *int
	CreatedAt     time.Time
}

type ApprovalVote struct {
	ID                uuid.UUID
	ApprovalRequestID uuid.UUID
	ReviewerID        uuid.UUID
	Decision          string
	Comment           string
	CreatedAt         time.Time
}

type ApprovalRule struct {
	ID            uuid.UUID
	OUID          uuid.UUID
	DocumentType  DocumentType
	MinApprovals  int
	ApproverGroup string
	CreatedAt     time.Time
}
