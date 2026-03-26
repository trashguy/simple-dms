package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/trashguy/simple-dms/internal/domain"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/storage"
)

type CreateTemplateInput struct {
	Name         string
	DocumentType domain.DocumentType
	OUID         *uuid.UUID
	Content      string
	IsDefault    bool
	CreatedBy    uuid.UUID
}

type UpdateTemplateInput struct {
	Name      *string
	OUID      *uuid.UUID
	Content   *string
	IsDefault *bool
}

type TemplateService struct {
	repo    *repository.TemplateRepository
	storage storage.Storage
}

func NewTemplateService(repo *repository.TemplateRepository, store storage.Storage) *TemplateService {
	return &TemplateService{repo: repo, storage: store}
}

func (s *TemplateService) Create(ctx context.Context, input CreateTemplateInput) (*domain.Template, error) {
	id := uuid.New()
	version := 1
	contentHash := hashContent(input.Content)
	now := time.Now()

	s3Key, err := s.storage.PutTemplate(ctx, id.String(), version,
		strings.NewReader(input.Content), int64(len(input.Content)))
	if err != nil {
		return nil, fmt.Errorf("storing template content: %w", err)
	}

	tmpl := &domain.Template{
		ID:           id,
		Name:         input.Name,
		DocumentType: input.DocumentType,
		OUID:         input.OUID,
		S3Key:        s3Key,
		ContentHash:  contentHash,
		Version:      version,
		IsDefault:    input.IsDefault,
		CreatedBy:    input.CreatedBy,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.repo.Create(ctx, tmpl); err != nil {
		return nil, fmt.Errorf("creating template record: %w", err)
	}

	return tmpl, nil
}

func (s *TemplateService) GetByID(ctx context.Context, id uuid.UUID) (*domain.Template, error) {
	tmpl, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("getting template: %w", err)
	}
	return tmpl, nil
}

func (s *TemplateService) GetContent(ctx context.Context, id uuid.UUID) (string, error) {
	tmpl, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("getting template: %w", err)
	}

	reader, err := s.storage.GetTemplate(ctx, tmpl.S3Key)
	if err != nil {
		return "", fmt.Errorf("reading template content: %w", err)
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("reading template body: %w", err)
	}

	return string(data), nil
}

func (s *TemplateService) GetDefaultContent(ctx context.Context, docType domain.DocumentType) (string, error) {
	tmpl, err := s.repo.GetDefault(ctx, docType)
	if err != nil {
		return "", fmt.Errorf("getting default template: %w", err)
	}

	reader, err := s.storage.GetTemplate(ctx, tmpl.S3Key)
	if err != nil {
		return "", fmt.Errorf("reading default template content: %w", err)
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("reading default template body: %w", err)
	}

	return string(data), nil
}

func (s *TemplateService) List(ctx context.Context, docType *domain.DocumentType) ([]domain.Template, error) {
	templates, err := s.repo.List(ctx, docType)
	if err != nil {
		return nil, fmt.Errorf("listing templates: %w", err)
	}
	return templates, nil
}

func (s *TemplateService) ListForOU(ctx context.Context, ouID uuid.UUID, docType *domain.DocumentType) ([]domain.Template, error) {
	templates, err := s.repo.ListForOU(ctx, ouID, docType)
	if err != nil {
		return nil, fmt.Errorf("listing templates for OU: %w", err)
	}
	return templates, nil
}

func (s *TemplateService) Update(ctx context.Context, id uuid.UUID, input UpdateTemplateInput) (*domain.Template, error) {
	tmpl, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("getting template for update: %w", err)
	}

	if input.Name != nil {
		tmpl.Name = *input.Name
	}

	if input.OUID != nil {
		tmpl.OUID = input.OUID
	}

	if input.IsDefault != nil {
		tmpl.IsDefault = *input.IsDefault
	}

	if input.Content != nil {
		tmpl.Version++
		tmpl.ContentHash = hashContent(*input.Content)

		s3Key, err := s.storage.PutTemplate(ctx, id.String(), tmpl.Version,
			strings.NewReader(*input.Content), int64(len(*input.Content)))
		if err != nil {
			return nil, fmt.Errorf("storing updated template content: %w", err)
		}
		tmpl.S3Key = s3Key
	}

	tmpl.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, tmpl); err != nil {
		return nil, fmt.Errorf("updating template record: %w", err)
	}

	return tmpl, nil
}

func (s *TemplateService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("deleting template: %w", err)
	}
	return nil
}

func hashContent(content string) string {
	h := sha256.Sum256([]byte(content))
	return fmt.Sprintf("%x", h)
}
