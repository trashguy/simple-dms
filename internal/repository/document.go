package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trashguy/simple-dms/internal/domain"
)

type DocumentFilter struct {
	OUID    *uuid.UUID
	Type    *domain.DocumentType
	Status  *domain.DocumentStatus
	Query   string
	Page    int
	PerPage int
}

type DocumentRepository struct {
	db *pgxpool.Pool
}

func NewDocumentRepository(db *pgxpool.Pool) *DocumentRepository {
	return &DocumentRepository{db: db}
}

func scanDocument(row pgx.Row) (*domain.Document, error) {
	var doc domain.Document
	err := row.Scan(
		&doc.ID,
		&doc.DocumentNumber,
		&doc.Title,
		&doc.Type,
		&doc.Status,
		&doc.Visibility,
		&doc.OUID,
		&doc.CurrentVersion,
		&doc.CreatedBy,
		&doc.CreatedAt,
		&doc.UpdatedAt,
		&doc.DeletedAt,
	)
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

const documentColumns = `id, document_number, title, document_type, status, visibility, ou_id, current_version, created_by, created_at, updated_at, deleted_at`

func (r *DocumentRepository) Create(ctx context.Context, doc *domain.Document) error {
	if doc.Visibility == "" {
		doc.Visibility = domain.VisibilityPrivate
	}
	_, err := r.db.Exec(ctx,
		`INSERT INTO documents (id, document_number, title, document_type, status, visibility, ou_id, current_version, created_by, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		doc.ID, doc.DocumentNumber, doc.Title, doc.Type, doc.Status, doc.Visibility,
		doc.OUID, doc.CurrentVersion, doc.CreatedBy, doc.CreatedAt, doc.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("inserting document: %w", err)
	}
	return nil
}

func (r *DocumentRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Document, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+documentColumns+`
		 FROM documents
		 WHERE id = $1 AND deleted_at IS NULL`, id)

	doc, err := scanDocument(row)
	if err != nil {
		return nil, fmt.Errorf("scanning document: %w", err)
	}
	return doc, nil
}

func (r *DocumentRepository) List(ctx context.Context, filter DocumentFilter) ([]domain.Document, error) {
	var (
		where []string
		args  []any
		argN  int
	)

	where = append(where, "deleted_at IS NULL")

	if filter.OUID != nil {
		argN++
		where = append(where, fmt.Sprintf("ou_id = $%d", argN))
		args = append(args, *filter.OUID)
	}
	if filter.Type != nil {
		argN++
		where = append(where, fmt.Sprintf("document_type = $%d", argN))
		args = append(args, *filter.Type)
	}
	if filter.Status != nil {
		argN++
		where = append(where, fmt.Sprintf("status = $%d", argN))
		args = append(args, *filter.Status)
	}
	if filter.Query != "" {
		argN++
		where = append(where, fmt.Sprintf("title ILIKE $%d", argN))
		args = append(args, "%"+filter.Query+"%")
	}

	perPage := filter.PerPage
	if perPage <= 0 {
		perPage = 20
	}
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * perPage

	argN++
	limitArg := argN
	argN++
	offsetArg := argN
	args = append(args, perPage, offset)

	query := fmt.Sprintf(
		`SELECT %s FROM documents WHERE %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d`,
		documentColumns,
		strings.Join(where, " AND "),
		limitArg,
		offsetArg,
	)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying documents: %w", err)
	}
	defer rows.Close()

	var docs []domain.Document
	for rows.Next() {
		var doc domain.Document
		err := rows.Scan(
			&doc.ID,
			&doc.DocumentNumber,
			&doc.Title,
			&doc.Type,
			&doc.Status,
			&doc.Visibility,
			&doc.OUID,
			&doc.CurrentVersion,
			&doc.CreatedBy,
			&doc.CreatedAt,
			&doc.UpdatedAt,
			&doc.DeletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning document row: %w", err)
		}
		docs = append(docs, doc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating document rows: %w", err)
	}

	return docs, nil
}

func (r *DocumentRepository) Update(ctx context.Context, doc *domain.Document) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE documents
		 SET title = $2, type = $3, status = $4, current_version = $5, updated_at = NOW()
		 WHERE id = $1 AND deleted_at IS NULL`,
		doc.ID, doc.Title, doc.Type, doc.Status, doc.CurrentVersion,
	)
	if err != nil {
		return fmt.Errorf("updating document: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("document not found")
	}
	return nil
}

func (r *DocumentRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.DocumentStatus) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE documents SET status = $2, updated_at = NOW()
		 WHERE id = $1 AND deleted_at IS NULL`,
		id, status,
	)
	if err != nil {
		return fmt.Errorf("updating document status: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("document not found")
	}
	return nil
}

func (r *DocumentRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE documents SET deleted_at = NOW(), updated_at = NOW()
		 WHERE id = $1 AND deleted_at IS NULL`,
		id,
	)
	if err != nil {
		return fmt.Errorf("soft-deleting document: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("document not found")
	}
	return nil
}

func (r *DocumentRepository) NextDocumentNumber(ctx context.Context, ouID uuid.UUID, docType domain.DocumentType, ouSlug string) (string, error) {
	prefix := strings.ToUpper(string(docType)) + "-" + strings.ToUpper(ouSlug)

	var nextVal int
	err := r.db.QueryRow(ctx,
		`INSERT INTO document_number_sequences (ou_id, doc_type, last_number)
		 VALUES ($1, $2, 1)
		 ON CONFLICT (ou_id, doc_type)
		 DO UPDATE SET last_number = document_number_sequences.last_number + 1
		 RETURNING last_number`,
		ouID, docType,
	).Scan(&nextVal)
	if err != nil {
		return "", fmt.Errorf("generating document number: %w", err)
	}

	return fmt.Sprintf("%s-%03d", prefix, nextVal), nil
}

func (r *DocumentRepository) UpdateVisibility(ctx context.Context, id uuid.UUID, visibility domain.DocumentVisibility) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE documents SET visibility = $2, updated_at = NOW()
		 WHERE id = $1 AND deleted_at IS NULL`,
		id, visibility,
	)
	if err != nil {
		return fmt.Errorf("updating visibility: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("document not found")
	}
	return nil
}

// Access group methods for restricted documents

func (r *DocumentRepository) SetAccessGroups(ctx context.Context, documentID uuid.UUID, groups []string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `DELETE FROM document_access_groups WHERE document_id = $1`, documentID)
	if err != nil {
		return err
	}

	for _, g := range groups {
		_, err = tx.Exec(ctx,
			`INSERT INTO document_access_groups (document_id, group_name) VALUES ($1, $2)`,
			documentID, g)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *DocumentRepository) GetAccessGroups(ctx context.Context, documentID uuid.UUID) ([]string, error) {
	rows, err := r.db.Query(ctx,
		`SELECT group_name FROM document_access_groups WHERE document_id = $1 ORDER BY group_name`,
		documentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, nil
}
