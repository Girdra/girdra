package mongo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/platform/config"
	platformmigrations "go.girdra.dev/girdra/internal/platform/migrations"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.uber.org/fx"
)

const (
	migrationCollectionName = "schema_migrations"
	// migrationDocumentID predates the public name; databases already hold it.
	migrationDocumentID    = "house"
	migrationLeaseDuration = 30 * time.Second
	migrationTimeout       = 10 * time.Minute
)

type mongoMigrationStore struct {
	collection    *mongo.Collection
	leaseDuration time.Duration
}

func newMongoMigrationStore(db *Database) *mongoMigrationStore {
	return &mongoMigrationStore{
		collection:    db.DB.Collection(migrationCollectionName),
		leaseDuration: migrationLeaseDuration,
	}
}

// Ensure writes the version of a new database before any other collection is
// created, so that an interrupted first start is never mistaken for unknown data.
func (s *mongoMigrationStore) Ensure(ctx context.Context, version int) error {
	count, err := s.collection.CountDocuments(ctx, bson.M{"_id": migrationDocumentID})
	if err != nil {
		return mapError(err)
	}

	if count > 0 {
		return nil
	}

	names, err := s.collection.Database().ListCollectionNames(ctx, bson.M{})
	if err != nil {
		return mapError(err)
	}

	for _, name := range names {
		if name != migrationCollectionName && !strings.HasPrefix(name, "system.") {
			// Another instance may have initialized the database in between.
			if count, err = s.collection.CountDocuments(ctx, bson.M{"_id": migrationDocumentID}); err != nil {
				return mapError(err)
			}

			if count > 0 {
				return nil
			}

			return fmt.Errorf(
				"%w: database %q contains %q",
				platformmigrations.ErrUnknownDatabase, s.collection.Database().Name(), name,
			)
		}
	}

	_, err = s.collection.UpdateOne(
		ctx,
		bson.M{"_id": migrationDocumentID},
		bson.M{"$setOnInsert": bson.M{
			"version":        version,
			"target_version": version,
			"updated_at":     time.Now().UTC(),
			"last_migration": "initial-schema",
			"last_status":    "success",
			"last_error":     "",
		}},
		options.UpdateOne().SetUpsert(true),
	)
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}

	return mapError(err)
}

func (s *mongoMigrationStore) Version(ctx context.Context) (int, error) {
	var document struct {
		Version int `bson:"version"`
	}
	if err := s.collection.FindOne(ctx, bson.M{"_id": migrationDocumentID}).Decode(&document); err != nil {
		return 0, mapError(err)
	}

	return document.Version, nil
}

func (s *mongoMigrationStore) Acquire(ctx context.Context) (platformmigrations.Lease, error) {
	token := uuid.NewV7().String()
	now := time.Now().UTC()

	result, err := s.collection.UpdateOne(ctx, bson.M{
		"_id": migrationDocumentID,
		"$or": bson.A{
			bson.M{"lock_until": nil},
			bson.M{"lock_until": bson.M{"$lte": now}},
		},
	}, bson.M{"$set": bson.M{
		"locked_by":  token,
		"lock_until": now.Add(s.leaseDuration),
	}})
	if err != nil {
		return "", mapError(err)
	}

	if result.MatchedCount != 1 {
		return "", errors.New("another instance is running the migrations")
	}

	return platformmigrations.Lease(token), nil
}

func (s *mongoMigrationStore) Renew(ctx context.Context, lease platformmigrations.Lease) error {
	now := time.Now().UTC()

	return s.updateLeased(ctx, lease, bson.M{"lock_until": now.Add(s.leaseDuration), "updated_at": now})
}

func (s *mongoMigrationStore) Release(ctx context.Context, lease platformmigrations.Lease) error {
	_, err := s.collection.UpdateOne(
		ctx,
		bson.M{"_id": migrationDocumentID, "locked_by": string(lease)},
		bson.M{"$unset": bson.M{"locked_by": "", "lock_until": ""}},
	)

	return mapError(err)
}

func (s *mongoMigrationStore) MarkStarted(
	ctx context.Context,
	lease platformmigrations.Lease,
	version int,
	name string,
) error {
	return s.updateLeased(ctx, lease, bson.M{
		"target_version": version,
		"last_migration": name,
		"last_status":    "started",
		"last_error":     "",
		"updated_at":     time.Now().UTC(),
	})
}

func (s *mongoMigrationStore) MarkFailed(
	ctx context.Context,
	lease platformmigrations.Lease,
	version int,
	name string,
	cause error,
) error {
	return s.updateLeased(ctx, lease, bson.M{
		"target_version": version,
		"last_migration": name,
		"last_status":    "failed",
		"last_error":     cause.Error(),
		"updated_at":     time.Now().UTC(),
	})
}

func (s *mongoMigrationStore) SetVersion(ctx context.Context, lease platformmigrations.Lease, version int) error {
	return s.updateLeased(ctx, lease, bson.M{
		"version":        version,
		"target_version": version,
		"last_status":    "success",
		"last_error":     "",
		"updated_at":     time.Now().UTC(),
	})
}

func (s *mongoMigrationStore) updateLeased(ctx context.Context, lease platformmigrations.Lease, set bson.M) error {
	result, err := s.collection.UpdateOne(ctx, bson.M{
		"_id":        migrationDocumentID,
		"locked_by":  string(lease),
		"lock_until": bson.M{"$gt": time.Now().UTC()},
	}, bson.M{"$set": set})
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount != 1 {
		return errors.New("the migration lock was lost")
	}

	return nil
}

// schemaMigrations lists the changes made after the first public schema.
func schemaMigrations(db *Database) []platformmigrations.Migration {
	return []platformmigrations.Migration{
		{Version: 43, Name: "keep-list-defaults", Up: db.keepListDefaults},
		{Version: 44, Name: "language-neutral-search", Up: db.dropSearchIndexesOfAnotherLanguage},
		{Version: 45, Name: "keep-item-prefix", Up: db.keepItemPrefix},
	}
}

func NewMigrationRunner(
	db *Database,
	notifier platformmigrations.FailureNotifier,
) (*platformmigrations.Runner, error) {
	return platformmigrations.NewRunner(newMongoMigrationStore(db), schemaMigrations(db), notifier)
}

// RunMigrations prepares the database before the application starts: schema
// version, missing migrations, indexes, then the optional validators.
func RunMigrations(
	lc fx.Lifecycle,
	cfg config.Config,
	db *Database,
	runner *platformmigrations.Runner,
) {
	lc.Append(fx.Hook{OnStart: func(ctx context.Context) error {
		return prepareDatabase(ctx, cfg, db, runner)
	}})
}

func prepareDatabase(
	ctx context.Context,
	cfg config.Config,
	db *Database,
	runner *platformmigrations.Runner,
) error {
	// A migration may legitimately outlast the start timeout of the container.
	migrationCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), migrationTimeout)
	defer cancel()

	if err := runner.Run(migrationCtx); err != nil {
		return err
	}

	indexCtx, cancelIndexes := context.WithTimeout(context.WithoutCancel(ctx), migrationTimeout)
	defer cancelIndexes()

	if err := db.ensureIndexes(indexCtx); err != nil {
		return err
	}

	if !cfg.MongoApplySchemas {
		return nil
	}

	schemaCtx, cancelSchemas := context.WithTimeout(context.WithoutCancel(ctx), operationTimeout)
	defer cancelSchemas()

	if err := db.ensureSchemas(schemaCtx); err != nil {
		return fmt.Errorf("MongoDB validators: %w", err)
	}

	return nil
}
