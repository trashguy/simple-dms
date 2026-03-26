package domain

import (
	"time"

	"github.com/google/uuid"
)

type Template struct {
	ID           uuid.UUID    `db:"id"`
	Name         string       `db:"name"`
	DocumentType DocumentType `db:"document_type"`
	OUID         *uuid.UUID   `db:"ou_id"`
	S3Key        string       `db:"s3_key"`
	ContentHash  string       `db:"content_hash"`
	Version      int          `db:"version"`
	IsDefault    bool         `db:"is_default"`
	CreatedBy    uuid.UUID    `db:"created_by"`
	CreatedAt    time.Time    `db:"created_at"`
	UpdatedAt    time.Time    `db:"updated_at"`
}
