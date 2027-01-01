package mongo

import (
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/live"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestProductivityHierarchyWritesJournalAtomically(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	repo := NewProductivityRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)

	space := productivity.Space{
		ID: "journal-space", OwnerID: "journal-owner", Name: "Initial space", Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateSpace(ctx, space); err != nil {
		t.Fatalf("create space: %v", err)
	}

	folder := productivity.Folder{
		ID: "journal-folder", OwnerID: space.OwnerID, SpaceID: space.ID, Name: "Initial folder",
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.CreateFolder(ctx, folder); err != nil {
		t.Fatalf("create folder: %v", err)
	}

	space.Name = "Updated space"
	space.Version = 2

	space.UpdatedAt = now.Add(time.Minute)
	if err := repo.UpdateSpace(ctx, space); err != nil {
		t.Fatalf("update space: %v", err)
	}

	folder.Name = "Updated folder"
	folder.Version = 2

	folder.UpdatedAt = now.Add(time.Minute)
	if err := repo.UpdateFolder(ctx, folder); err != nil {
		t.Fatalf("update folder: %v", err)
	}

	staleSpace := space

	staleSpace.Name = "Rejected space"
	if err := repo.UpdateSpace(ctx, staleSpace); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale space update error = %v, want conflict", err)
	}

	staleFolder := folder

	staleFolder.Name = "Rejected folder"
	if err := repo.UpdateFolder(ctx, staleFolder); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale folder update error = %v, want conflict", err)
	}

	events, head, err := repo.syncJournal.ReadAfter(ctx, space.OwnerID, space.ID, 0, 10)
	if err != nil {
		t.Fatalf("read hierarchy journal: %v", err)
	}

	assertHierarchyJournalEvents(t, events, head, []struct {
		entity   string
		entityID string
		op       string
	}{
		{entity: "space", entityID: space.ID, op: "created"},
		{entity: "folder", entityID: folder.ID, op: "created"},
		{entity: "space", entityID: space.ID, op: "updated"},
		{entity: "folder", entityID: folder.ID, op: "updated"},
	})

	eventCount, err := db.DB.Collection("sync_events").CountDocuments(ctx, bson.M{
		"owner_id": space.OwnerID,
	})
	if err != nil || eventCount != 4 {
		t.Fatalf("journal event count = %d, error = %v, want 4", eventCount, err)
	}

	storedSpace, err := repo.GetSpace(ctx, space.OwnerID, space.ID)
	if err != nil || storedSpace.Name != "Updated space" || storedSpace.Version != 2 {
		t.Fatalf("stored space = %#v, error = %v", storedSpace, err)
	}

	storedFolder, err := repo.GetFolder(ctx, folder.OwnerID, folder.ID)
	if err != nil || storedFolder.Name != "Updated folder" || storedFolder.Version != 2 {
		t.Fatalf("stored folder = %#v, error = %v", storedFolder, err)
	}
}

func TestArchivingHierarchyContainersLeavesMongoDescendantsActive(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	repo := NewProductivityRepository(db)
	service := productivity.NewOrganizationService(repo, domain.UTCClock{})

	space, err := service.CreateSpace(ctx, "archive-owner", productivity.Space{Name: "Maison"})
	if err != nil {
		t.Fatalf("create space: %v", err)
	}

	folder, err := service.CreateFolder(ctx, "archive-owner", productivity.Folder{
		SpaceID: space.ID, Name: "Cuisine",
	})
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}

	list, err := service.CreateList(ctx, "archive-owner", productivity.OrganizationList{
		Name: "Travaux", SpaceID: space.ID, FolderID: folder.ID,
	})
	if err != nil {
		t.Fatalf("create list: %v", err)
	}

	folder, err = service.ArchiveFolder(ctx, "archive-owner", folder.ID, folder.Version, false)
	if err != nil || !folder.IsArchived() {
		t.Fatalf("archive non-empty folder: %+v, %v", folder, err)
	}

	space, err = service.ArchiveSpace(ctx, "archive-owner", space.ID, space.Version, false)
	if err != nil || !space.IsArchived() {
		t.Fatalf("archive non-empty space: %+v, %v", space, err)
	}

	active := false

	lists, err := service.ListLists(ctx, "archive-owner", productivity.OrganizationFilter{Archived: &active})
	if err != nil || len(lists) != 1 || lists[0].ID != list.ID || lists[0].IsArchived() {
		t.Fatalf("active list not preserved in Mongo: %+v, %v", lists, err)
	}

	storedFolder, err := service.GetFolder(ctx, "archive-owner", folder.ID)
	if err != nil || !storedFolder.IsArchived() {
		t.Fatalf("archived folder not persisted: %+v, %v", storedFolder, err)
	}

	storedSpace, err := service.GetSpace(ctx, "archive-owner", space.ID)
	if err != nil || !storedSpace.IsArchived() {
		t.Fatalf("archived space not persisted: %+v, %v", storedSpace, err)
	}
}

func assertHierarchyJournalEvents(
	t *testing.T,
	events []live.JournalEvent,
	head uint64,
	want []struct {
		entity   string
		entityID string
		op       string
	},
) {
	t.Helper()

	if head != uint64(len(want)) || len(events) != len(want) {
		t.Fatalf("hierarchy journal events = %#v, head=%d; want %d events", events, head, len(want))
	}

	for index, event := range events {
		if event.Seq != uint64(index+1) || event.Entity != want[index].entity ||
			event.EntityID != want[index].entityID || event.Version != uint64(index/2+1) ||
			event.Operation != want[index].op || event.ClientMutationID != "" {
			t.Errorf("hierarchy journal event %d = %#v", index, event)
		}
	}
}
