package mongo

import (
	"context"

	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/setup"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// SetupRepository stores the first settings and the owner's account together.
type SetupRepository struct {
	db       *Database
	settings *SettingsRepository
}

func NewSetupRepository(db *Database) *SetupRepository {
	return &SetupRepository{db: db, settings: NewSettingsRepository(db)}
}

// Install runs in one transaction. The unique index on the settings type lets
// one concurrent installation through; the others find its settings.
func (r *SetupRepository) Install(
	ctx context.Context,
	value settings.RuntimeSettings,
	createOwner func(context.Context) error,
) error {
	value.Version = 1

	dto, err := r.settings.cipher.seal(toSettingsDTO(value))
	if err != nil {
		return err
	}

	return r.db.withTransaction(ctx, func(ctx context.Context) error {
		count, err := r.settings.collection.CountDocuments(ctx, runtimeSettingsFilter())
		if err != nil {
			return err
		}

		if count > 0 {
			return setup.ErrClosed
		}

		if _, err = r.settings.collection.InsertOne(ctx, dto); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				return setup.ErrClosed
			}

			return err
		}

		return createOwner(ctx)
	})
}

func runtimeSettingsFilter() bson.M {
	return bson.M{"$or": bson.A{
		bson.M{"type": settings.TypeRuntime},
		bson.M{"document_id": settings.DocumentID},
	}}
}
