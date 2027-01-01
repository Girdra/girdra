package mongo

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// financialIntegrationDatabaseForTest opens a dedicated temporary MongoDB database (indexes are created and the database is dropped during cleanup).
func financialIntegrationDatabaseForTest(
	t *testing.T,
) (*Database, context.Context, func()) {
	t.Helper()

	uri := mongoIntegrationURI(t)

	setupCtx, setupCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer setupCancel()

	client, err := mongo.Connect(
		options.Client().ApplyURI(uri).SetServerSelectionTimeout(2 * time.Second),
	)
	if err != nil {
		t.Fatalf("connect MongoDB integration server: %v", err)
	}

	db := &Database{
		Client: client,
		DB:     &safeDatabase{Database: client.Database(mongoIntegrationDatabaseName("girdra_fin_it_"))},
	}
	if err := client.Ping(setupCtx, nil); err != nil {
		_ = client.Disconnect(context.Background())

		t.Fatalf("MongoDB integration server is configured but unavailable: %v", err)
	}

	if err := db.ensureIndexes(setupCtx); err != nil {
		_ = client.Disconnect(context.Background())

		t.Fatalf("create MongoDB integration indexes: %v", err)
	}

	if err := db.DB.Drop(setupCtx); err != nil {
		_ = client.Disconnect(context.Background())

		t.Fatalf("reset MongoDB integration database: %v", err)
	}

	if err := db.ensureIndexes(setupCtx); err != nil {
		_ = client.Disconnect(context.Background())

		t.Fatalf("recreate MongoDB integration indexes: %v", err)
	}

	cleanup := func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()

		_ = db.DB.Drop(cleanupCtx)
		_ = client.Disconnect(cleanupCtx)
	}

	return db, context.Background(), cleanup
}
