package mongo

import (
	"errors"
	"sync"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestImportedItemReservesPublicNumbersAcrossLists(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	const owner = "import-owner"
	for _, listID := range []string{"list-a", "list-b"} {
		if _, err := db.DB.Collection("organization_lists").InsertOne(ctx, bson.M{
			"id": listID, "owner_id": owner, "space_id": "space",
		}); err != nil {
			t.Fatal(err)
		}
	}

	repository := NewProductivityRepository(db)
	now := time.Now().UTC()

	item := productivity.Item{
		ID: "first", PublicID: "HS-42", OwnerID: owner, ListID: "list-a",
		Type: "task", Title: "First", Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repository.CreateImportedItem(ctx, item); err != nil {
		t.Fatal(err)
	}

	item.ID, item.PublicID, item.ListID = "second", "HS-7", "list-b"
	if err := repository.CreateImportedItem(ctx, item); err != nil {
		t.Fatal(err)
	}

	got, err := repository.GetItemByPublicID(ctx, owner, "HS-42")
	if err != nil || got.ID != "first" || got.ListID != "list-a" {
		t.Fatalf("imported item = %+v, %v", got, err)
	}

	next, err := repository.NextItemPublicIDForPrefix(ctx, owner, "HS")
	if err != nil || next != "HS-43" {
		t.Fatalf("next public ID = %q, %v; want HS-43", next, err)
	}

	item.ID, item.PublicID = "duplicate", "HS-42"
	if err := repository.CreateImportedItem(ctx, item); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate public ID error = %v, want conflict", err)
	}

	next, err = repository.NextItemPublicIDForPrefix(ctx, owner, "HS")
	if err != nil || next != "HS-44" {
		t.Fatalf("next public ID after conflict = %q, %v; want HS-44", next, err)
	}
}

func TestImportedItemConflictRollsBackNewSequence(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	const owner = "import-owner"
	if _, err := db.DB.Collection("organization_lists").InsertOne(ctx, bson.M{
		"id": "list", "owner_id": owner, "space_id": "space",
	}); err != nil {
		t.Fatal(err)
	}

	repository := NewProductivityRepository(db)
	now := time.Now().UTC()

	item := productivity.Item{
		ID: "existing", PublicID: "BUG-90", OwnerID: owner, ListID: "list",
		Type: "task", Title: "Existing", Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repository.CreateItem(ctx, item); err != nil {
		t.Fatal(err)
	}

	item.ID = "duplicate"
	if err := repository.CreateImportedItem(ctx, item); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate public ID error = %v, want conflict", err)
	}

	exists, err := repository.HasItemPrefix(ctx, owner, "BUG")
	if err != nil || exists {
		t.Fatalf("sequence exists after rejected import = %t, %v; want false", exists, err)
	}
}

func TestImportedItemAndAllocationShareOneSequence(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	const owner = "import-owner"
	if _, err := db.DB.Collection("organization_lists").InsertOne(ctx, bson.M{
		"id": "list", "owner_id": owner, "space_id": "space",
	}); err != nil {
		t.Fatal(err)
	}

	repository := NewProductivityRepository(db)
	if err := repository.CreateItemPrefix(ctx, owner, "HS"); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	item := productivity.Item{
		ID: "imported", PublicID: "HS-100", OwnerID: owner, ListID: "list",
		Type: "task", Title: "Imported", Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	start := make(chan struct{})

	var (
		importedErr, allocationErr error
		allocated                  string
		work                       sync.WaitGroup
	)

	work.Add(2)
	go func() {
		defer work.Done()

		<-start

		importedErr = repository.CreateImportedItem(ctx, item)
	}()
	go func() {
		defer work.Done()

		<-start

		allocated, allocationErr = repository.NextItemPublicIDForPrefix(ctx, owner, "HS")
	}()

	close(start)
	work.Wait()

	if importedErr != nil || allocationErr != nil {
		t.Fatalf("concurrent import = %v, allocation = %v", importedErr, allocationErr)
	}

	if allocated != "HS-1" && allocated != "HS-101" {
		t.Fatalf("concurrent allocation = %q, want HS-1 or HS-101", allocated)
	}

	next, err := repository.NextItemPublicIDForPrefix(ctx, owner, "HS")
	if err != nil || (next != "HS-101" && next != "HS-102") || next == allocated {
		t.Fatalf("subsequent allocation = %q, %v after %q", next, err, allocated)
	}
}

func TestImportedItemThroughServiceKeepsIDAndNextNumber(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	const owner = "import-owner"
	if _, err := db.DB.Collection("organization_lists").InsertOne(ctx, bson.M{
		"id": "list", "owner_id": owner, "space_id": "space", "domain": "follow_up_list",
	}); err != nil {
		t.Fatal(err)
	}

	repository := NewProductivityRepository(db)
	service := productivity.NewOrganizationService(repository, domain.UTCClock{})

	imported, err := service.CreateImportedItem(ctx, owner, "list", productivity.Item{
		PublicID: "HS-123", Type: "task", Title: "Imported",
	})
	if err != nil || imported.PublicID != "HS-123" {
		t.Fatalf("imported item = %+v, %v", imported, err)
	}

	stored, err := repository.GetItemByPublicID(ctx, owner, "HS-123")
	if err != nil || stored.ID != imported.ID {
		t.Fatalf("stored item = %+v, %v", stored, err)
	}

	next, err := service.CreateItem(ctx, owner, "list", productivity.Item{
		Type: "task", Title: "Next", ItemPrefix: "HS",
	})
	if err != nil || next.PublicID != "HS-124" {
		t.Fatalf("new item = %+v, %v; want HS-124", next, err)
	}
}
