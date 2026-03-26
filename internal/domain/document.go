package domain

import (
	"time"

	"github.com/google/uuid"
)

type DocumentStatus string

const (
	DocumentStatusDraft      DocumentStatus = "draft"
	DocumentStatusInReview   DocumentStatus = "in_review"
	DocumentStatusApproved   DocumentStatus = "approved"
	DocumentStatusSuperseded DocumentStatus = "superseded"
	DocumentStatusArchived   DocumentStatus = "archived"
)

type DocumentType string

const (
	DocumentTypeSOP     DocumentType = "sop"
	DocumentTypeRunbook DocumentType = "runbook"
	DocumentTypeDR      DocumentType = "dr"
	DocumentTypePolicy  DocumentType = "policy"
)

type DocumentVisibility string

const (
	VisibilityPrivate    DocumentVisibility = "private"
	VisibilityRestricted DocumentVisibility = "restricted"
	VisibilityInternal   DocumentVisibility = "internal"
)

type Document struct {
	ID             uuid.UUID
	DocumentNumber string
	Title          string
	Type           DocumentType
	Status         DocumentStatus
	Visibility     DocumentVisibility
	OUID           uuid.UUID
	CurrentVersion int
	CreatedBy      uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      *time.Time
}
