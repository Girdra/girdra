package mongo

// English and French content is intentional: the Mongo text index must support both languages.

import (
	"testing"
	"time"

	platformmigrations "go.girdra.dev/girdra/internal/platform/migrations"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestMongoMigrationRebuildsTheSearchIndexesOnce(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if err := newMongoMigrationStore(db).Ensure(ctx, platformmigrations.Baseline); err != nil {
		t.Fatal(err)
	}

	insertSearchJournalLists(t, ctx, db, [2]string{"owner", "list"})

	for collection, index := range map[string]mongo.IndexModel{
		"organization_items": {
			Keys:    bson.D{{Key: "$**", Value: "text"}},
			Options: options.Index().SetDefaultLanguage("french").SetName("item_content_text"),
		},
		"organization_item_comments": {
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "body", Value: "text"}},
			Options: options.Index().SetDefaultLanguage("french").SetName("owner_item_comment_body_text"),
		},
		"attachments": {
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "original_filename", Value: "text"}},
			Options: options.Index().SetDefaultLanguage("french").SetName("owner_item_attachment_name_text"),
		},
	} {
		if _, err := db.DB.Collection(collection).Indexes().CreateOne(ctx, index); err != nil {
			t.Fatal(err)
		}
	}

	repository := NewProductivityRepository(db)
	now := time.Now().UTC()

	if err := repository.CreateItem(ctx, productivity.Item{
		ID: "item", OwnerID: "owner", ListID: "list", Type: "task", Title: "Avoir",
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	if err := startOn(t, ctx, db); err != nil {
		t.Fatal(err)
	}

	// Replayed on the new indexes, the migration must not drop them.
	if err := db.dropSearchIndexesOfAnotherLanguage(ctx); err != nil {
		t.Fatal(err)
	}

	results, err := repository.SearchItems(ctx, "owner", "avoir", "", "", "", false)
	if err != nil || len(results) != 1 {
		t.Fatalf("a French stop word is not found after the migration: %+v, %v", results, err)
	}
}

func TestProductivitySearchFindsEnglishAndFrenchContent(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	insertSearchJournalLists(t, ctx, db, [2]string{"owner", "list"})

	repository := NewProductivityRepository(db)
	now := time.Now().UTC()

	for id, title := range map[string]string{
		"english": "Renew the car insurances for my son",
		"french":  "Préparer l'ordre du jour, les réunions et l’école",
	} {
		if err := repository.CreateItem(ctx, productivity.Item{
			ID: id, OwnerID: "owner", ListID: "list", Type: "task", Title: title,
			Version: 1, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}

	for query, want := range map[string]string{
		"insurances": "english", "insurance": "english", "INSURENCES": "english",
		"renew the car insurances": "english", "the": "english", "son": "english",
		"réunions": "french", "reunion": "french", "Réunion": "french", "prépare": "french",
		"ordre": "french", "ecole": "french", "les": "french", "préparer l'ordre du jour": "french",
	} {
		results, err := repository.SearchItems(ctx, "owner", query, "", "", "", false)
		if err != nil || len(results) != 1 || results[0].Item.ID != want {
			t.Errorf("%q = %+v, %v; want %s", query, results, err, want)
		}
	}
}
