package mongo

import (
	"errors"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestProductivityItemMetadataWritesJournal(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	now := time.Now().UTC()
	ownerID, workspaceID := "metadata-journal-owner", "metadata-journal-workspace"
	listID, itemID := "metadata-journal-list", "metadata-journal-item"

	if _, err := repo.organizationLists.InsertOne(ctx, organizationListDTO{
		ID: listID, OwnerID: ownerID, SpaceID: workspaceID,
	}); err != nil {
		t.Fatalf("insert parent list: %v", err)
	}

	if _, err := repo.items.InsertOne(ctx, itemDTO(productivity.Item{
		ID: itemID, ListID: listID, OwnerID: ownerID, Type: "task", Title: "Parent item",
		Version: 1, CreatedAt: now, UpdatedAt: now,
	})); err != nil {
		t.Fatalf("insert parent item: %v", err)
	}

	link := productivity.ItemLink{
		ID: "metadata-journal-link", OwnerID: ownerID, ItemID: itemID,
		Kind: productivity.ItemLinkWeb, URL: "https://example.com",
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateItemLink(ctx, link); err != nil {
		t.Fatalf("create item link: %v", err)
	}

	comment := productivity.ItemComment{
		ID: "metadata-journal-comment", OwnerID: ownerID, ItemID: itemID,
		Body: "Initial comment", Author: ownerID, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateItemComment(ctx, comment); err != nil {
		t.Fatalf("create item comment: %v", err)
	}

	field := productivity.FieldDefinition{
		ID: "metadata-journal-field", ListID: listID, OwnerID: ownerID,
		Name: "Priority", Type: productivity.FieldText, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateFieldDefinition(ctx, field); err != nil {
		t.Fatalf("create field definition: %v", err)
	}

	link.Title, link.Version = "Updated link", 2

	link.UpdatedAt = now.Add(time.Minute)
	if err := repo.UpdateItemLink(ctx, link, 1); err != nil {
		t.Fatalf("update item link: %v", err)
	}

	comment.Body, comment.Version = "Updated comment", 2

	comment.UpdatedAt = now.Add(time.Minute)
	if err := repo.UpdateItemComment(ctx, comment); err != nil {
		t.Fatalf("update item comment: %v", err)
	}

	field.Name, field.Version = "Updated priority", 2

	field.UpdatedAt = now.Add(time.Minute)
	if err := repo.UpdateFieldDefinition(ctx, field); err != nil {
		t.Fatalf("update field definition: %v", err)
	}

	staleLink := link

	staleLink.Title, staleLink.Version = "Stale link", 3
	if err := repo.UpdateItemLink(ctx, staleLink, 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale item link update error = %v, want conflict", err)
	}

	staleComment := comment

	staleComment.Body, staleComment.Version = "Stale comment", 2
	if err := repo.UpdateItemComment(ctx, staleComment); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale item comment update error = %v, want conflict", err)
	}

	staleField := field

	staleField.Name, staleField.Version = "Stale field", 2
	if err := repo.UpdateFieldDefinition(ctx, staleField); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale field update error = %v, want conflict", err)
	}

	events, head, err := repo.syncJournal.ReadAfter(ctx, ownerID, workspaceID, 0, 10)
	if err != nil {
		t.Fatalf("read metadata journal: %v", err)
	}

	want := []struct {
		entity   string
		entityID string
		version  uint64
		op       string
	}{
		{"item_link", link.ID, 1, "created"},
		{"item_comment", comment.ID, 1, "created"},
		{"field", field.ID, 1, "created"},
		{"item_link", link.ID, 2, "updated"},
		{"item_comment", comment.ID, 2, "updated"},
		{"field", field.ID, 2, "updated"},
	}
	if head != uint64(len(want)) || len(events) != len(want) {
		t.Fatalf("journal events = %d, head = %d; want %d events", len(events), head, len(want))
	}

	for index, expected := range want {
		event := events[index]
		if event.Seq != uint64(index+1) || event.WorkspaceID != workspaceID ||
			event.Entity != expected.entity || event.EntityID != expected.entityID ||
			event.Version != expected.version || event.Operation != expected.op ||
			event.ClientMutationID != "" {
			t.Errorf("event %d = %#v; want seq=%d workspace=%q entity=%q id=%q version=%d op=%q and no mutation ID",
				index, event, index+1, workspaceID, expected.entity, expected.entityID, expected.version, expected.op)
		}
	}

	var storedEvent map[string]any
	if err := db.DB.Collection("sync_events").FindOne(ctx, bson.M{
		"owner_id": ownerID, "seq": uint64(1),
	}).Decode(&storedEvent); err != nil {
		t.Fatalf("read stored event: %v", err)
	}

	delete(storedEvent, "_id")

	if len(storedEvent) != 9 {
		t.Errorf("stored event has %d fields, want payload-free event fields only: %#v", len(storedEvent), storedEvent)
	}
}

func TestConcurrentBlockingItemLinksCannotCreateCycle(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	repo := NewProductivityRepository(db)
	service := productivity.NewOrganizationService(repo, domain.UTCClock{})
	now := time.Now().UTC()
	ownerID, listID, workspaceID := "cycle-owner", "cycle-list", "cycle-workspace"

	if _, err := repo.organizationLists.InsertOne(ctx, organizationListDTO{
		ID: listID, OwnerID: ownerID, SpaceID: workspaceID,
	}); err != nil {
		t.Fatalf("insert parent list: %v", err)
	}

	for _, id := range []string{"cycle-a", "cycle-b"} {
		if _, err := repo.items.InsertOne(ctx, itemDTO(productivity.Item{
			ID: id, ListID: listID, OwnerID: ownerID, Type: "task", Title: id,
			Version: 1, CreatedAt: now, UpdatedAt: now,
		})); err != nil {
			t.Fatalf("insert item %s: %v", id, err)
		}
	}

	start := make(chan struct{})
	results := make(chan error, 2)

	var workers sync.WaitGroup

	for _, pair := range [][2]string{{"cycle-a", "cycle-b"}, {"cycle-b", "cycle-a"}} {
		pair := pair

		workers.Add(1)
		go func() {
			defer workers.Done()

			<-start

			_, err := service.CreateItemLink(ctx, ownerID, pair[0], productivity.ItemLink{
				Kind: productivity.ItemLinkBlocks, TargetItemID: pair[1],
			})
			results <- err
		}()
	}

	close(start)
	workers.Wait()
	close(results)

	succeeded, rejected := 0, 0

	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, domain.ErrInvalid):
			rejected++
		default:
			t.Fatalf("concurrent dependency creation failed unexpectedly: %v", err)
		}
	}

	if succeeded != 1 || rejected != 1 {
		t.Fatalf("successes = %d, cycle rejections = %d, want one each", succeeded, rejected)
	}
}
