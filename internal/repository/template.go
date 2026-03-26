package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trashguy/simple-dms/internal/domain"
)

const templateColumns = `id, name, document_type, ou_id, s3_key, content_hash, version, is_default, created_by, created_at, updated_at`

type TemplateRepository struct {
	db *pgxpool.Pool
}

func NewTemplateRepository(db *pgxpool.Pool) *TemplateRepository {
	return &TemplateRepository{db: db}
}

func (r *TemplateRepository) Create(ctx context.Context, tmpl *domain.Template) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO templates (id, name, document_type, ou_id, s3_key, content_hash, version, is_default, created_by, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		tmpl.ID, tmpl.Name, tmpl.DocumentType, tmpl.OUID, tmpl.S3Key, tmpl.ContentHash,
		tmpl.Version, tmpl.IsDefault, tmpl.CreatedBy, tmpl.CreatedAt, tmpl.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("inserting template: %w", err)
	}
	return nil
}

func (r *TemplateRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Template, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+templateColumns+` FROM templates WHERE id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("querying template: %w", err)
	}

	tmpl, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[domain.Template])
	if err != nil {
		return nil, fmt.Errorf("scanning template: %w", err)
	}

	return &tmpl, nil
}

// List returns templates filtered by document type and/or OU.
// If ouID is provided, returns templates for that OU plus global templates (ou_id IS NULL).
func (r *TemplateRepository) List(ctx context.Context, docType *domain.DocumentType) ([]domain.Template, error) {
	var rows pgx.Rows
	var err error

	if docType != nil {
		rows, err = r.db.Query(ctx,
			`SELECT `+templateColumns+` FROM templates WHERE document_type = $1 ORDER BY ou_id NULLS LAST, name`, *docType)
	} else {
		rows, err = r.db.Query(ctx,
			`SELECT `+templateColumns+` FROM templates ORDER BY ou_id NULLS LAST, name`)
	}
	if err != nil {
		return nil, fmt.Errorf("querying templates: %w", err)
	}

	templates, err := pgx.CollectRows(rows, pgx.RowToStructByName[domain.Template])
	if err != nil {
		return nil, fmt.Errorf("scanning templates: %w", err)
	}

	return templates, nil
}

// ListForOU returns templates available to a specific OU (its own + global).
func (r *TemplateRepository) ListForOU(ctx context.Context, ouID uuid.UUID, docType *domain.DocumentType) ([]domain.Template, error) {
	var rows pgx.Rows
	var err error

	if docType != nil {
		rows, err = r.db.Query(ctx,
			`SELECT `+templateColumns+` FROM templates
			 WHERE document_type = $1 AND (ou_id = $2 OR ou_id IS NULL)
			 ORDER BY ou_id NULLS LAST, name`, *docType, ouID)
	} else {
		rows, err = r.db.Query(ctx,
			`SELECT `+templateColumns+` FROM templates
			 WHERE ou_id = $1 OR ou_id IS NULL
			 ORDER BY ou_id NULLS LAST, name`, ouID)
	}
	if err != nil {
		return nil, fmt.Errorf("querying templates for OU: %w", err)
	}

	templates, err := pgx.CollectRows(rows, pgx.RowToStructByName[domain.Template])
	if err != nil {
		return nil, fmt.Errorf("scanning templates: %w", err)
	}

	return templates, nil
}

// GetDefault gets the default template for a document type.
// Prefers OU-specific default, falls back to global default.
func (r *TemplateRepository) GetDefault(ctx context.Context, docType domain.DocumentType) (*domain.Template, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+templateColumns+` FROM templates
		 WHERE document_type = $1 AND is_default = true
		 ORDER BY ou_id NULLS LAST LIMIT 1`, docType)
	if err != nil {
		return nil, fmt.Errorf("querying default template: %w", err)
	}

	tmpl, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[domain.Template])
	if err != nil {
		return nil, fmt.Errorf("scanning default template: %w", err)
	}

	return &tmpl, nil
}

// GetDefaultForOU gets the default template for a type within a specific OU.
// Falls back to the global default if no OU-specific default exists.
func (r *TemplateRepository) GetDefaultForOU(ctx context.Context, docType domain.DocumentType, ouID uuid.UUID) (*domain.Template, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+templateColumns+` FROM templates
		 WHERE document_type = $1 AND is_default = true
		 AND (ou_id = $2 OR ou_id IS NULL)
		 ORDER BY ou_id NULLS LAST LIMIT 1`, docType, ouID)
	if err != nil {
		return nil, fmt.Errorf("querying default template for OU: %w", err)
	}

	tmpl, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[domain.Template])
	if err != nil {
		return nil, fmt.Errorf("scanning default template: %w", err)
	}

	return &tmpl, nil
}

func (r *TemplateRepository) Update(ctx context.Context, tmpl *domain.Template) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE templates
		 SET name = $2, ou_id = $3, s3_key = $4, content_hash = $5, version = $6, is_default = $7, updated_at = $8
		 WHERE id = $1`,
		tmpl.ID, tmpl.Name, tmpl.OUID, tmpl.S3Key, tmpl.ContentHash, tmpl.Version, tmpl.IsDefault, tmpl.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("updating template: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("template not found")
	}
	return nil
}

func (r *TemplateRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `DELETE FROM templates WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting template: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("template not found")
	}
	return nil
}
