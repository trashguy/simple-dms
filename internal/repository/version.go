package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trashguy/simple-dms/internal/domain"
)

const versionColumns = `id, document_id, version_number, s3_key, content_hash, change_note, created_by, created_at, size_bytes`

type VersionRepository struct {
	db *pgxpool.Pool
}

func NewVersionRepository(db *pgxpool.Pool) *VersionRepository {
	return &VersionRepository{db: db}
}

func scanVersion(row pgx.Row) (*domain.Version, error) {
	var v domain.Version
	err := row.Scan(
		&v.ID,
		&v.DocumentID,
		&v.VersionNumber,
		&v.S3Key,
		&v.ContentHash,
		&v.ChangeNote,
		&v.CreatedBy,
		&v.CreatedAt,
		&v.SizeBytes,
	)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *VersionRepository) Create(ctx context.Context, ver *domain.Version) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO versions (id, document_id, version_number, s3_key, content_hash, change_note, created_by, created_at, size_bytes)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		ver.ID, ver.DocumentID, ver.VersionNumber, ver.S3Key,
		ver.ContentHash, ver.ChangeNote, ver.CreatedBy, ver.CreatedAt, ver.SizeBytes,
	)
	if err != nil {
		return fmt.Errorf("inserting version: %w", err)
	}
	return nil
}

func (r *VersionRepository) GetByDocumentAndNumber(ctx context.Context, documentID uuid.UUID, versionNumber int) (*domain.Version, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+versionColumns+`
		 FROM versions
		 WHERE document_id = $1 AND version_number = $2`,
		documentID, versionNumber,
	)

	v, err := scanVersion(row)
	if err != nil {
		return nil, fmt.Errorf("scanning version: %w", err)
	}
	return v, nil
}

func (r *VersionRepository) ListByDocument(ctx context.Context, documentID uuid.UUID) ([]domain.Version, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+versionColumns+`
		 FROM versions
		 WHERE document_id = $1
		 ORDER BY version_number DESC`,
		documentID,
	)
	if err != nil {
		return nil, fmt.Errorf("querying versions: %w", err)
	}
	defer rows.Close()

	var versions []domain.Version
	for rows.Next() {
		var v domain.Version
		err := rows.Scan(
			&v.ID,
			&v.DocumentID,
			&v.VersionNumber,
			&v.S3Key,
			&v.ContentHash,
			&v.ChangeNote,
			&v.CreatedBy,
			&v.CreatedAt,
			&v.SizeBytes,
		)
		if err != nil {
			return nil, fmt.Errorf("scanning version row: %w", err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating version rows: %w", err)
	}

	return versions, nil
}

func (r *VersionRepository) GetLatestByDocument(ctx context.Context, documentID uuid.UUID) (*domain.Version, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+versionColumns+`
		 FROM versions
		 WHERE document_id = $1
		 ORDER BY version_number DESC
		 LIMIT 1`,
		documentID,
	)

	v, err := scanVersion(row)
	if err != nil {
		return nil, fmt.Errorf("scanning latest version: %w", err)
	}
	return v, nil
}
