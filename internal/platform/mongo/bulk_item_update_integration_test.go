package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestProductivityRepositoryBulkItemUpdateIsAtomicAndVersioned(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	repo := NewProductivityRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)

	space := productivity.Space{
		ID: "bulk-space", OwnerID: "bulk-owner", Name: "Bulk", Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateSpace(ctx, space); err != nil {
		t.Fatalf("create space: %v", err)
	}

	list := productivity.OrganizationList{
		ID: "bulk-list", OwnerID: "bulk-owner", Name: "Bulk", Domain: "tasks", SpaceID: space.ID, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateOrganizationList(ctx, list); err != nil {
		t.Fatalf("create list: %v", err)
	}

	items := []productivity.Item{
		{
			ID:        "bulk-one",
			OwnerID:   list.OwnerID,
			ListID:    list.ID,
			Type:      "task",
			Title:     "Un",
			Version:   1,
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:        "bulk-two",
			OwnerID:   list.OwnerID,
			ListID:    list.ID,
			Type:      "task",
			Title:     "Deux",
			Version:   1,
			CreatedAt: now,
			UpdatedAt: now,
		},
	}
	for _, item := range items {
		if err := repo.CreateItem(ctx, item); err != nil {
			t.Fatalf("create item %s: %v", item.ID, err)
		}
	}

	for index := range items {
		items[index].Title = "Updated"
		items[index].Version = 2
		items[index].UpdatedAt = now.Add(time.Minute)
	}

	if err := repo.BulkUpdateItems(ctx, items); err != nil {
		t.Fatalf("bulk update: %v", err)
	}

	events, head, err := repo.syncJournal.ReadAfter(ctx, list.OwnerID, space.ID, 3, 10)
	if err != nil || head != 5 || len(events) != 2 ||
		events[0].Seq != 4 || events[0].EntityID != "bulk-one" ||
		events[0].Version != 2 || events[1].Seq != 5 ||
		events[1].EntityID != "bulk-two" || events[1].Version != 2 {
		t.Fatalf("bulk journal = %#v, head=%d, err=%v", events, head, err)
	}

	stored, err := repo.GetItemsByIDs(ctx, list.OwnerID, []string{"bulk-one", "bulk-two"})
	if err != nil || len(stored) != 2 || stored[0].Version != 2 || stored[1].Version != 2 {
		t.Fatalf("bulk readback = %#v, err=%v", stored, err)
	}

	stale := []productivity.Item{stored[0], stored[1]}
	stale[0].Version = 2 // stale CAS: expects stored version 1
	stale[0].Title = "Must not be written"
	stale[1].Version = 3

	stale[1].Title = "Must be canceled with the batch"
	if err = repo.BulkUpdateItems(ctx, stale); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale bulk error = %v, want conflict", err)
	}

	stored, err = repo.GetItemsByIDs(ctx, list.OwnerID, []string{"bulk-one", "bulk-two"})
	if err != nil || len(stored) != 2 {
		t.Fatalf("read after stale bulk = %#v, err=%v", stored, err)
	}

	for _, item := range stored {
		if item.Title != "Updated" || item.Version != 2 {
			t.Fatalf("stale bulk partially committed: %+v", item)
		}
	}

	events, head, err = repo.syncJournal.ReadAfter(ctx, list.OwnerID, space.ID, 5, 10)
	if err != nil || head != 5 || len(events) != 0 {
		t.Fatalf("stale bulk added journal events = %#v, head=%d, err=%v", events, head, err)
	}
}
