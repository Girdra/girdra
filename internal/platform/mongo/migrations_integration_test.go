package mongo

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/platform/config"
	platformmigrations "go.girdra.dev/girdra/internal/platform/migrations"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func migrationIntegrationDatabase(
	t *testing.T,
) (*Database, context.Context, func()) {
	t.Helper()

	uri := mongoIntegrationURI(t)

	setupCtx, setupCancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer setupCancel()

	client, err := mongo.Connect(
		options.Client().
			ApplyURI(uri).
			SetServerSelectionTimeout(2 * time.Second),
	)
	if err != nil {
		t.Fatalf("connect MongoDB integration server: %v", err)
	}

	db := &Database{
		Client:         client,
		settingsCipher: testSettingsCipher(t),
		DB:             &safeDatabase{Database: client.Database(mongoIntegrationDatabaseName("girdra_mig_it_"))},
	}
	if err := client.Ping(setupCtx, nil); err != nil {
		_ = client.Disconnect(context.Background())

		t.Fatalf(
			"MongoDB integration server is configured but unavailable: %v",
			err,
		)
	}

	cleanup := func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			30*time.Second,
		)
		defer cleanupCancel()

		_ = db.DB.Drop(cleanupCtx)
		_ = client.Disconnect(cleanupCtx)
	}

	return db, context.Background(), cleanup
}

func startOn(t *testing.T, ctx context.Context, db *Database) error {
	t.Helper()

	runner, err := NewMigrationRunner(db, nil)
	if err != nil {
		t.Fatal(err)
	}

	return prepareDatabase(ctx, config.Config{MongoApplySchemas: true}, db, runner)
}

func TestMongoEmptyDatabaseStartsTwice(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	for range 2 {
		if err := startOn(t, ctx, db); err != nil {
			t.Fatal(err)
		}
	}

	version, err := newMongoMigrationStore(db).Version(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if want := platformmigrations.Baseline + len(schemaMigrations(db)); version != want {
		t.Fatalf("version %d, want %d", version, want)
	}

	// These two unique constraints protect data written by concurrent requests.
	for collection, index := range map[string]string{
		"organization_items": organizationItemPublicIDIndexName,
		"saved_views":        savedViewIdentityIndexName,
	} {
		specifications, err := db.DB.Collection(collection).Indexes().ListSpecifications(ctx)
		if err != nil {
			t.Fatal(err)
		}

		found := false
		for _, specification := range specifications {
			found = found || specification.Name == index && specification.Unique != nil && *specification.Unique
		}

		if !found {
			t.Errorf("%s: unique index %s is missing", collection, index)
		}
	}
}

func TestMongoUnknownDatabaseIsRefusedUntouched(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if _, err := db.DB.Collection("someone_else").InsertOne(ctx, bson.M{"value": 1}); err != nil {
		t.Fatal(err)
	}

	if err := startOn(t, ctx, db); !errors.Is(err, platformmigrations.ErrUnknownDatabase) {
		t.Fatalf("got %v", err)
	}

	names, err := db.DB.ListCollectionNames(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}

	if len(names) != 1 || names[0] != "someone_else" {
		t.Fatalf("collections changed: %v", names)
	}
}

func TestMongoOldSchemaIsRefused(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if _, err := db.DB.Collection(migrationCollectionName).
		InsertOne(ctx, bson.M{"_id": migrationDocumentID, "version": 41}); err != nil {
		t.Fatal(err)
	}

	if err := startOn(t, ctx, db); !errors.Is(err, platformmigrations.ErrUnsupportedVersion) {
		t.Fatalf("got %v", err)
	}
}

func TestMongoMigrationLeaseIsExclusive(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	store := newMongoMigrationStore(db)
	if err := store.Ensure(ctx, platformmigrations.Baseline); err != nil {
		t.Fatal(err)
	}

	lease, err := store.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = store.Acquire(ctx); err == nil {
		t.Fatal("a second lease was granted")
	}

	if err = store.SetVersion(ctx, "stolen", 99); err == nil {
		t.Fatal("a stranger changed the version")
	}

	if err = errors.Join(store.Renew(ctx, lease), store.Release(ctx, lease)); err != nil {
		t.Fatal(err)
	}

	if _, err = store.Acquire(ctx); err != nil {
		t.Fatalf("the released lock is still held: %v", err)
	}
}
