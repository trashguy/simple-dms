package domain

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID          uuid.UUID
	ExternalID  string
	Email       string
	DisplayName string
	Groups      []string
	IsService   bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
