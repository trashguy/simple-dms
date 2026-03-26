package storage

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/trashguy/simple-dms/internal/config"
)

type Storage interface {
	PutDocument(ctx context.Context, documentID string, version int, content io.Reader, size int64) (string, error)
	GetDocument(ctx context.Context, s3Key string) (io.ReadCloser, error)
	DeleteDocument(ctx context.Context, s3Key string) error
	PutTemplate(ctx context.Context, templateID string, version int, content io.Reader, size int64) (string, error)
	GetTemplate(ctx context.Context, s3Key string) (io.ReadCloser, error)
	Ping(ctx context.Context) error
}

type S3Storage struct {
	client *s3.Client
	bucket string
	logger *slog.Logger
}

func NewS3Storage(ctx context.Context, cfg config.S3Config, logger *slog.Logger) (*S3Storage, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.Region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("loading aws config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.Endpoint)
		o.UsePathStyle = cfg.UsePathStyle
	})

	return &S3Storage{
		client: client,
		bucket: cfg.Bucket,
		logger: logger,
	}, nil
}

func (s *S3Storage) PutDocument(ctx context.Context, documentID string, version int, content io.Reader, size int64) (string, error) {
	key := fmt.Sprintf("documents/%s/v%d.md", documentID, version)
	return key, s.put(ctx, key, content, size)
}

func (s *S3Storage) GetDocument(ctx context.Context, s3Key string) (io.ReadCloser, error) {
	return s.get(ctx, s3Key)
}

func (s *S3Storage) DeleteDocument(ctx context.Context, s3Key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(s3Key),
	})
	return err
}

func (s *S3Storage) PutTemplate(ctx context.Context, templateID string, version int, content io.Reader, size int64) (string, error) {
	key := fmt.Sprintf("templates/%s/v%d.md", templateID, version)
	return key, s.put(ctx, key, content, size)
}

func (s *S3Storage) GetTemplate(ctx context.Context, s3Key string) (io.ReadCloser, error) {
	return s.get(ctx, s3Key)
}

func (s *S3Storage) Ping(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(s.bucket),
	})
	return err
}

func (s *S3Storage) put(ctx context.Context, key string, content io.Reader, size int64) error {
	contentType := "text/markdown; charset=utf-8"
	input := &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        content,
		ContentType: aws.String(contentType),
	}
	if size > 0 {
		input.ContentLength = aws.Int64(size)
	}
	_, err := s.client.PutObject(ctx, input)
	if err != nil {
		return fmt.Errorf("putting object %s: %w", key, err)
	}
	s.logger.Debug("stored object", "key", key, "size", size)
	return nil
}

func (s *S3Storage) get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("getting object %s: %w", key, err)
	}
	return out.Body, nil
}
