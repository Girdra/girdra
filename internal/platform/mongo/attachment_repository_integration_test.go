package mongo

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/attachment"
	"go.girdra.dev/girdra/internal/document"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestMongoAttachmentsRememberTheirStorage(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	repository := NewAttachmentRepository(db)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	latest := func(backend, want string) {
		t.Helper()

		if got, err := repository.LatestKey(ctx, backend); err != nil || got != want {
			t.Fatalf("LatestKey(%s) = %q, %v, want %q", backend, got, err, want)
		}
	}

	latest(document.BackendS3, "")

	// An attachment written before the field existed.
	if _, err := repository.collection.InsertOne(ctx, bson.M{
		"id": "legacy", "owner_id": "owner", "owner_type": attachment.OwnerItem, "item_id": "item",
		"object_key": "girdra/legacy", "original_filename": "old.pdf", "content_type": "application/pdf",
		"size_bytes": 1, "sha256": "hash", "version": 1, "created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}

	if err := repository.Create(ctx, attachment.Attachment{
		ID: "local", OwnerID: "owner", Owner: attachment.Owner{Type: attachment.OwnerItem, ItemID: "item"},
		Backend: document.BackendDisk, ObjectKey: "2026/local", Version: 1,
		CreatedAt: now.Add(time.Hour), UpdatedAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	latest(document.BackendS3, "girdra/legacy")
	latest(document.BackendDisk, "2026/local")

	for id, backend := range map[string]string{
		"legacy": document.BackendS3,
		"local":  document.BackendDisk,
	} {
		value, err := repository.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}

		if value.Backend != backend {
			t.Fatalf("%s backend = %q, want %q", id, value.Backend, backend)
		}

		// Any later change keeps the storage.
		value.Version++
		if err = repository.Update(ctx, value); err != nil {
			t.Fatal(err)
		}

		if value, err = repository.Get(ctx, id); err != nil || value.Backend != backend {
			t.Fatalf("%s backend after an update = %q, %v", id, value.Backend, err)
		}
	}

	latest(document.BackendS3, "girdra/legacy")
}
