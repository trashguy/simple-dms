package domain

import (
	"time"

	"github.com/google/uuid"
)

type Version struct {
	ID            uuid.UUID
	DocumentID    uuid.UUID
	VersionNumber int
	S3Key         string
	ContentHash   string
	ChangeNote    string
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
	SizeBytes     int64
}
