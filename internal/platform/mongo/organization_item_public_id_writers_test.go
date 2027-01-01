package mongo

import (
	"context"
	"regexp"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestOrganizationItemPublicIDSurvivesUpdateAndArchive(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	owner := "editable-owner"
	if _, err := db.DB.Collection("organization_lists").InsertOne(ctx, bson.M{
		"id": "follow_up_list", "owner_id": owner, "space_id": "editable-workspace",
	}); err != nil {
		t.Fatal(err)
	}

	repository := NewProductivityRepository(db)

	item := productivity.Item{
		ID: "editable-item", OwnerID: owner, ListID: "follow_up_list", Type: "task",
		Title: "Initial", Version: 1, CreatedAt: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC),
	}
	if err := repository.CreateItem(ctx, item); err != nil {
		t.Fatalf("create item: %v", err)
	}

	assertOrganizationItemHasPublicID(t, ctx, db, item.ID, owner)

	item.Title = "Edited"
	item.Version = 2
	archivedAt := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	item.ArchivedAt = &archivedAt

	item.UpdatedAt = *item.ArchivedAt
	if err := repository.UpdateItem(ctx, item); err != nil {
		t.Fatalf("update and archive item: %v", err)
	}

	assertOrganizationItemHasPublicID(t, ctx, db, item.ID, owner)

	var archived struct {
		ArchivedAt time.Time `bson:"archived_at"`
	}
	if err := db.DB.Collection("organization_items").FindOne(ctx,
		bson.M{"id": item.ID, "owner_id": owner}).Decode(&archived); err != nil {
		t.Fatal(err)
	}

	if !archived.ArchivedAt.Equal(*item.ArchivedAt) {
		t.Fatalf("archived_at = %s, want %s", archived.ArchivedAt, *item.ArchivedAt)
	}
}

func assertOrganizationItemHasPublicID(t *testing.T, ctx context.Context, db *Database, id, owner string) {
	t.Helper()

	var item struct {
		PublicID string `bson:"public_id"`
	}
	if err := db.DB.Collection("organization_items").
		FindOne(ctx, bson.M{"id": id, "owner_id": owner}).
		Decode(&item); err != nil {
		t.Fatalf("read item %s: %v", id, err)
	}

	if !regexp.MustCompile(`^TASK-[1-9][0-9]*$`).MatchString(item.PublicID) {
		t.Fatalf("item %s public ID = %q", id, item.PublicID)
	}
}
