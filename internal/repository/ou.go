package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trashguy/simple-dms/internal/domain"
)

type OURepository struct {
	db *pgxpool.Pool
}

func NewOURepository(db *pgxpool.Pool) *OURepository {
	return &OURepository{db: db}
}

func (r *OURepository) Create(ctx context.Context, name, slug string, parentID *uuid.UUID) (*domain.OU, error) {
	var path string
	var depth int

	if parentID != nil {
		parent, err := r.GetByID(ctx, *parentID)
		if err != nil {
			return nil, fmt.Errorf("looking up parent OU: %w", err)
		}
		path = parent.Path + "/" + slug
		depth = parent.Depth + 1
	} else {
		path = slug
		depth = 0
	}

	id := uuid.New()

	rows, err := r.db.Query(ctx,
		`INSERT INTO ous (id, name, slug, parent_id, path, depth)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id, name, slug, parent_id, path, depth, created_at, updated_at`,
		id, name, slug, parentID, path, depth)
	if err != nil {
		return nil, fmt.Errorf("inserting OU: %w", err)
	}

	ou, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[domain.OU])
	if err != nil {
		return nil, fmt.Errorf("scanning inserted OU: %w", err)
	}

	return &ou, nil
}

func (r *OURepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.OU, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, name, slug, parent_id, path, depth, created_at, updated_at
		 FROM ous WHERE id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("querying OU: %w", err)
	}

	ou, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[domain.OU])
	if err != nil {
		return nil, fmt.Errorf("scanning OU: %w", err)
	}

	return &ou, nil
}

func (r *OURepository) List(ctx context.Context) ([]domain.OU, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, name, slug, parent_id, path, depth, created_at, updated_at
		 FROM ous ORDER BY path`)
	if err != nil {
		return nil, fmt.Errorf("querying OUs: %w", err)
	}

	ous, err := pgx.CollectRows(rows, pgx.RowToStructByName[domain.OU])
	if err != nil {
		return nil, fmt.Errorf("scanning OUs: %w", err)
	}

	return ous, nil
}

func (r *OURepository) ListChildren(ctx context.Context, parentID uuid.UUID) ([]domain.OU, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, name, slug, parent_id, path, depth, created_at, updated_at
		 FROM ous WHERE parent_id = $1 ORDER BY path`, parentID)
	if err != nil {
		return nil, fmt.Errorf("querying child OUs: %w", err)
	}

	ous, err := pgx.CollectRows(rows, pgx.RowToStructByName[domain.OU])
	if err != nil {
		return nil, fmt.Errorf("scanning child OUs: %w", err)
	}

	return ous, nil
}

func (r *OURepository) Update(ctx context.Context, id uuid.UUID, name, slug string) (*domain.OU, error) {
	rows, err := r.db.Query(ctx,
		`UPDATE ous SET name = $2, slug = $3, updated_at = NOW()
		 WHERE id = $1
		 RETURNING id, name, slug, parent_id, path, depth, created_at, updated_at`,
		id, name, slug)
	if err != nil {
		return nil, fmt.Errorf("updating OU: %w", err)
	}

	ou, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[domain.OU])
	if err != nil {
		return nil, fmt.Errorf("scanning updated OU: %w", err)
	}

	return &ou, nil
}

func (r *OURepository) Delete(ctx context.Context, id uuid.UUID) error {
	var childCount int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM ous WHERE parent_id = $1`, id).Scan(&childCount)
	if err != nil {
		return fmt.Errorf("checking child OUs: %w", err)
	}
	if childCount > 0 {
		return fmt.Errorf("cannot delete OU: it has %d child OUs", childCount)
	}

	var docCount int
	err = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM documents WHERE ou_id = $1`, id).Scan(&docCount)
	if err != nil {
		return fmt.Errorf("checking documents: %w", err)
	}
	if docCount > 0 {
		return fmt.Errorf("cannot delete OU: it has %d documents", docCount)
	}

	ct, err := r.db.Exec(ctx, `DELETE FROM ous WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting OU: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("OU not found")
	}

	return nil
}
