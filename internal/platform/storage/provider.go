// Package storage chooses where attachments are written and finds where they are.
package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"girdra.dev/girdra/internal/attachment"
	"girdra.dev/girdra/internal/document"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/platform/disk"
	"girdra.dev/girdra/internal/platform/s3"
	"girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

const probeTimeout = 10 * time.Second

// Provider writes on disk unless S3 is enabled. It reads the active runtime
// settings for each operation, so a change applies without a restart.
type Provider struct {
	settings *settings.Controller
	disk     *disk.BlobStore
	keys     attachment.KeySampler
}

func NewProvider(controller *settings.Controller, local *disk.BlobStore, keys attachment.KeySampler) *Provider {
	return &Provider{settings: controller, disk: local, keys: keys}
}

// Store returns the store of new files.
func (p *Provider) Store(ctx context.Context) (document.BlobStore, error) {
	if snapshot := p.settings.Current(); snapshot != nil && snapshot.State.Settings.ObjectStorageEnabled {
		return p.StoreFor(ctx, document.BackendS3)
	}

	return p.StoreFor(ctx, document.BackendDisk)
}

// StoreFor returns the store of existing files. S3 files stay readable while its
// settings are kept, even when new files go to disk.
func (p *Provider) StoreFor(_ context.Context, backend string) (document.BlobStore, error) {
	switch backend {
	case document.BackendDisk:
		return p.disk, nil
	case document.BackendS3:
		snapshot := p.settings.Current()
		if snapshot == nil {
			return nil, errors.Join(domain.ErrInvalid, errors.New("object storage is not configured"))
		}

		return openS3(snapshot.State.Settings)
	default:
		return nil, fmt.Errorf("unknown storage backend %q", backend)
	}
}

func openS3(value settings.RuntimeSettings) (document.BlobStore, error) {
	if value.ObjectStorageEndpoint == "" {
		return nil, errors.Join(domain.ErrInvalid, errors.New("object storage is not configured"))
	}

	store, err := s3.New(s3Config(value))
	if err != nil {
		return nil, errors.Join(domain.ErrInvalid, err)
	}

	return store, nil
}

func s3Config(value settings.RuntimeSettings) s3.Config {
	return s3.Config{
		Endpoint:     value.ObjectStorageEndpoint,
		Region:       value.ObjectStorageRegion,
		Bucket:       value.ObjectStorageBucket,
		Prefix:       value.ObjectStoragePrefix,
		AccessKeyID:  value.ObjectStorageAccessKeyID,
		SecretKey:    value.ObjectStorageSecretKey,
		UsePathStyle: value.ObjectStorageUsePathStyle,
	}
}

// CheckStart fails when new files go to a directory that cannot be written. With
// S3 enabled the directory is not needed, so the problem is only logged.
func (p *Provider) CheckStart(logger *zap.Logger) error {
	err := p.disk.Check()
	if err == nil {
		return nil
	}

	if snapshot := p.settings.Current(); snapshot != nil && snapshot.State.Settings.ObjectStorageEnabled {
		logger.Warn("local attachment storage is unavailable; new files go to S3", zap.Error(err))

		return nil
	}

	return fmt.Errorf("%w; mount a volume writable by the application user or set GIRDRA_FILES_DIR", err)
}

// CheckChange refuses settings that would lose access to files or send new ones
// to a directory that cannot be written.
func (p *Provider) CheckChange(ctx context.Context, previous, next settings.RuntimeSettings) error {
	if previous.ObjectStorageEnabled && !next.ObjectStorageEnabled {
		if err := p.disk.Check(); err != nil {
			return fmt.Errorf(
				"%w: le dossier des fichiers n’est pas accessible en écriture, S3 ne peut pas être désactivé (%w)",
				domain.ErrInvalid,
				err,
			)
		}
	}

	before, after := s3Config(previous), s3Config(next)
	// Stored keys already contain their prefix: it only applies to new files.
	before.Prefix, after.Prefix = "", ""

	if before == after || before.Endpoint == "" {
		return nil
	}

	key, err := p.keys.LatestKey(ctx, document.BackendS3)
	if err != nil {
		return fmt.Errorf("find an attachment stored on S3: %w", err)
	}

	if key == "" {
		return nil
	}

	// Files that are already unreachable do not block a repair of the settings.
	if readErr := probe(ctx, next, key); readErr != nil && probe(ctx, previous, key) == nil {
		// The cause is not wrapped: a missing object must not turn into a missing page.
		return fmt.Errorf(
			"%w: des documents sont enregistrés sur le stockage S3 actuel et ne seraient plus lisibles "+
				"avec ces réglages. Copiez-les d’abord vers le nouveau stockage, avec les mêmes clés (%v)",
			domain.ErrInvalid,
			readErr,
		)
	}

	return nil
}

func probe(ctx context.Context, value settings.RuntimeSettings, key string) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	store, err := openS3(value)
	if err != nil {
		return err
	}

	content, err := store.Open(ctx, key)
	if err != nil {
		return err
	}

	return content.Close()
}

var _ document.StoreProvider = (*Provider)(nil)
