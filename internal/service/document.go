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

type CreateDocumentInput struct {
	Title      string
	Type       domain.DocumentType
	Visibility domain.DocumentVisibility
	OUID       uuid.UUID
	Content    string
	CreatedBy  uuid.UUID
	OUSlug     string
}

type DocumentService struct {
	docs    *repository.DocumentRepository
	vers    *repository.VersionRepository
	storage storage.Storage
}

func NewDocumentService(
	docs *repository.DocumentRepository,
	vers *repository.VersionRepository,
	store storage.Storage,
) *DocumentService {
	return &DocumentService{
		docs:    docs,
		vers:    vers,
		storage: store,
	}
}

func (s *DocumentService) Create(ctx context.Context, input CreateDocumentInput) (*domain.Document, error) {
	docNumber, err := s.docs.NextDocumentNumber(ctx, input.OUID, input.Type, input.OUSlug)
	if err != nil {
		return nil, fmt.Errorf("generating document number: %w", err)
	}

	docID := uuid.New()
	now := time.Now()

	contentBytes := []byte(input.Content)
	contentHash := fmt.Sprintf("%x", sha256.Sum256(contentBytes))

	s3Key, err := s.storage.PutDocument(ctx, docID.String(), 1, strings.NewReader(input.Content), int64(len(contentBytes)))
	if err != nil {
		return nil, fmt.Errorf("storing document content: %w", err)
	}

	ver := &domain.Version{
		ID:            uuid.New(),
		DocumentID:    docID,
		VersionNumber: 1,
		S3Key:         s3Key,
		ContentHash:   contentHash,
		ChangeNote:    "Initial version",
		CreatedBy:     input.CreatedBy,
		CreatedAt:     now,
		SizeBytes:     int64(len(contentBytes)),
	}
	if err := s.vers.Create(ctx, ver); err != nil {
		return nil, fmt.Errorf("creating version record: %w", err)
	}

	visibility := input.Visibility
	if visibility == "" {
		visibility = domain.VisibilityPrivate
	}

	doc := &domain.Document{
		ID:             docID,
		DocumentNumber: docNumber,
		Title:          input.Title,
		Type:           input.Type,
		Status:         domain.DocumentStatusDraft,
		Visibility:     visibility,
		OUID:           input.OUID,
		CurrentVersion: 1,
		CreatedBy:      input.CreatedBy,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.docs.Create(ctx, doc); err != nil {
		return nil, fmt.Errorf("creating document record: %w", err)
	}

	return doc, nil
}

func (s *DocumentService) GetByID(ctx context.Context, id uuid.UUID) (*domain.Document, error) {
	doc, err := s.docs.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("getting document: %w", err)
	}
	return doc, nil
}

func (s *DocumentService) GetContent(ctx context.Context, id uuid.UUID) (string, error) {
	ver, err := s.vers.GetLatestByDocument(ctx, id)
	if err != nil {
		return "", fmt.Errorf("getting latest version: %w", err)
	}

	reader, err := s.storage.GetDocument(ctx, ver.S3Key)
	if err != nil {
		return "", fmt.Errorf("reading document content: %w", err)
	}
	defer reader.Close()

	content, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("reading content body: %w", err)
	}

	return string(content), nil
}

func (s *DocumentService) GetVersionContent(ctx context.Context, documentID uuid.UUID, versionNum int) (string, error) {
	ver, err := s.vers.GetByDocumentAndNumber(ctx, documentID, versionNum)
	if err != nil {
		return "", fmt.Errorf("getting version: %w", err)
	}

	reader, err := s.storage.GetDocument(ctx, ver.S3Key)
	if err != nil {
		return "", fmt.Errorf("reading version content: %w", err)
	}
	defer reader.Close()

	content, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("reading content body: %w", err)
	}

	return string(content), nil
}

func (s *DocumentService) UpdateContent(ctx context.Context, id uuid.UUID, content string, changeNote string, userID uuid.UUID) (*domain.Version, error) {
	doc, err := s.docs.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("getting document: %w", err)
	}

	newVersionNum := doc.CurrentVersion + 1
	contentBytes := []byte(content)
	contentHash := fmt.Sprintf("%x", sha256.Sum256(contentBytes))

	s3Key, err := s.storage.PutDocument(ctx, id.String(), newVersionNum, strings.NewReader(content), int64(len(contentBytes)))
	if err != nil {
		return nil, fmt.Errorf("storing updated content: %w", err)
	}

	now := time.Now()
	ver := &domain.Version{
		ID:            uuid.New(),
		DocumentID:    id,
		VersionNumber: newVersionNum,
		S3Key:         s3Key,
		ContentHash:   contentHash,
		ChangeNote:    changeNote,
		CreatedBy:     userID,
		CreatedAt:     now,
		SizeBytes:     int64(len(contentBytes)),
	}
	if err := s.vers.Create(ctx, ver); err != nil {
		return nil, fmt.Errorf("creating version record: %w", err)
	}

	doc.CurrentVersion = newVersionNum
	doc.UpdatedAt = now
	if err := s.docs.Update(ctx, doc); err != nil {
		return nil, fmt.Errorf("updating document current version: %w", err)
	}

	return ver, nil
}

func (s *DocumentService) List(ctx context.Context, filter repository.DocumentFilter) ([]domain.Document, error) {
	docs, err := s.docs.List(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("listing documents: %w", err)
	}
	return docs, nil
}

func (s *DocumentService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.docs.Delete(ctx, id); err != nil {
		return fmt.Errorf("deleting document: %w", err)
	}
	return nil
}
