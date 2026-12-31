package s3

import (
	"context"
	"errors"

	"girdra.dev/girdra/internal/document"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/settings"
)

// RuntimeStoreProvider builds a store from the active runtime settings for each
// operation. Credential rotations therefore take effect without restarting Fx.
type RuntimeStoreProvider struct {
	settings *settings.Controller
}

func NewRuntimeStoreProvider(
	settings *settings.Controller,
) *RuntimeStoreProvider {
	return &RuntimeStoreProvider{settings: settings}
}

func (p *RuntimeStoreProvider) Store(
	context.Context,
) (document.BlobStore, error) {
	snapshot := p.settings.Current()
	if snapshot == nil || !snapshot.State.Settings.ObjectStorageEnabled {
		return nil, errors.Join(
			domain.ErrInvalid,
			errors.New("object storage is not configured"),
		)
	}

	value := snapshot.State.Settings

	store, err := New(Config{
		Endpoint:     value.ObjectStorageEndpoint,
		Region:       value.ObjectStorageRegion,
		Bucket:       value.ObjectStorageBucket,
		Prefix:       value.ObjectStoragePrefix,
		AccessKeyID:  value.ObjectStorageAccessKeyID,
		SecretKey:    value.ObjectStorageSecretKey,
		UsePathStyle: value.ObjectStorageUsePathStyle,
	})
	if err != nil {
		return nil, errors.Join(domain.ErrInvalid, err)
	}

	return store, nil
}

var _ document.StoreProvider = (*RuntimeStoreProvider)(nil)
