package domain

import (
	"time"

	"github.com/google/uuid"
)

type OU struct {
	ID        uuid.UUID  `db:"id"`
	Name      string     `db:"name"`
	Slug      string     `db:"slug"`
	ParentID  *uuid.UUID `db:"parent_id"`
	Path      string     `db:"path"`
	Depth     int        `db:"depth"`
	CreatedAt time.Time  `db:"created_at"`
	UpdatedAt time.Time  `db:"updated_at"`
}
