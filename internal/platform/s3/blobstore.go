// Package s3 provides an S3-compatible implementation of document.BlobStore.
//
// It targets any S3-compatible object storage (AWS S3,
// MinIO, ...) through the AWS SDK for Go v2 with a custom endpoint and path-style
// addressing. Only this package imports the AWS SDK; the business layer depends
// solely on document.BlobStore.
package s3

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscreds "github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"go.girdra.dev/girdra/internal/document"
	"go.girdra.dev/girdra/internal/domain"
)

// Config holds the connection parameters for an S3-compatible bucket.
type Config struct {
	Endpoint     string
	Region       string
	Bucket       string
	Prefix       string
	AccessKeyID  string
	SecretKey    string
	UsePathStyle bool
}

// objectAPI is the minimal subset of the S3 client used by the store. It keeps the
// AWS SDK out of the store logic so the streaming/hashing behaviour can be unit tested.
type objectAPI interface {
	PutObject(
		ctx context.Context,
		params *awss3.PutObjectInput,
		optFns ...func(*awss3.Options),
	) (*awss3.PutObjectOutput, error)
	GetObject(
		ctx context.Context,
		params *awss3.GetObjectInput,
		optFns ...func(*awss3.Options),
	) (*awss3.GetObjectOutput, error)
}

// BlobStore stores document blobs in an S3-compatible bucket.
type BlobStore struct {
	api    objectAPI
	bucket string
	prefix string
}

// New builds a BlobStore from a Config using static credentials and a custom endpoint.
func New(cfg Config) (*BlobStore, error) {
	endpoint, err := validateConfig(cfg)
	if err != nil {
		return nil, err
	}

	client := awss3.New(awss3.Options{
		Region:       cfg.Region,
		BaseEndpoint: aws.String(endpoint),
		UsePathStyle: cfg.UsePathStyle,
		Credentials: awscreds.NewStaticCredentialsProvider(
			cfg.AccessKeyID,
			cfg.SecretKey,
			"",
		),
	})

	return &BlobStore{
		api:    client,
		bucket: cfg.Bucket,
		prefix: strings.Trim(cfg.Prefix, "/"),
	}, nil
}

func validateConfig(cfg Config) (string, error) {
	if strings.TrimSpace(cfg.Region) == "" {
		return "", errors.New("s3: region is required")
	}

	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return "", errors.New("s3: bucket is required")
	}

	if strings.ContainsAny(bucket, "/\\") {
		return "", errors.New("s3: bucket must be a bucket name, not a path")
	}

	if strings.TrimSpace(cfg.AccessKeyID) == "" ||
		strings.TrimSpace(cfg.SecretKey) == "" {
		return "", errors.New("s3: static credentials are required")
	}

	prefix := strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	if strings.Contains(prefix, "..") || strings.Contains(prefix, "\\") {
		return "", errors.New("s3: prefix must not contain path traversal")
	}

	endpoint, err := url.ParseRequestURI(cfg.Endpoint)
	if err != nil || endpoint == nil || endpoint.Host == "" ||
		(endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return "", errors.New(
			"s3: endpoint must be an absolute http or https URL",
		)
	}

	return endpoint.String(), nil
}

// Put streams the blob to a temporary file (never holding it entirely in memory),
// computes its SHA-256 and size, then uploads it to the bucket under a generated key.
func (s *BlobStore) Put(
	ctx context.Context,
	blob document.Blob,
) (document.StoredBlob, error) {
	temp, err := os.CreateTemp("", "girdra-document-*")
	if err != nil {
		return document.StoredBlob{}, err
	}
	defer func() {
		_ = temp.Close()
		_ = os.Remove(temp.Name())
	}()

	hash := sha256.New()

	size, err := io.Copy(io.MultiWriter(temp, hash), blob.Content)
	if err != nil {
		return document.StoredBlob{}, err
	}

	if _, err := temp.Seek(0, io.SeekStart); err != nil {
		return document.StoredBlob{}, err
	}

	key, err := document.NewKey()
	if err != nil {
		return document.StoredBlob{}, fmt.Errorf("generate object key: %w", err)
	}

	if s.prefix != "" {
		key = path.Join(s.prefix, key)
	}

	contentType := blob.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	if _, err := s.api.PutObject(ctx, &awss3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          temp,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String(contentType),
	}); err != nil {
		return document.StoredBlob{}, fmt.Errorf(
			"put S3 object in bucket %q: %w",
			s.bucket,
			err,
		)
	}

	return document.StoredBlob{
		Backend: document.BackendS3,
		Key:     key,
		Size:    size,
		SHA256:  hex.EncodeToString(hash.Sum(nil)),
	}, nil
}

// Open returns a streaming reader over the stored object.
func (s *BlobStore) Open(
	ctx context.Context,
	key string,
) (io.ReadCloser, error) {
	out, err := s.api.GetObject(
		ctx,
		&awss3.GetObjectInput{
			Bucket: aws.String(s.bucket),
			Key:    aws.String(key),
		},
	)
	if err != nil {
		return nil, translateError(err)
	}

	return out.Body, nil
}

// translateError maps S3 "not found" responses to the domain error.
func translateError(err error) error {
	if err == nil {
		return nil
	}

	if _, ok := errors.AsType[*s3types.NoSuchKey](err); ok {
		return domain.ErrNotFound
	}

	if apiErr, ok := errors.AsType[smithy.APIError](err); ok {
		switch apiErr.ErrorCode() {
		case "NoSuchKey", "NotFound", "404":
			return domain.ErrNotFound
		}
	}

	return fmt.Errorf("s3: %w", err)
}

var _ document.BlobStore = (*BlobStore)(nil)
