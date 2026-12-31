package mongo

import (
	"context"
	"testing"
	"time"
)

func TestSyncJournalScopedMutationsIsolateSequencesAndNoops(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	ownerID := "sync-journal-scoped-owner"
	firstWorkspace, secondWorkspace := "sync-journal-space-a", "sync-journal-space-b"
	mutations := []syncMutation{
		{
			workspaceID: firstWorkspace, entity: "item", entityID: "item-a",
			version: 1, operation: "created",
		},
		{
			workspaceID: secondWorkspace, entity: "item", entityID: "item-b",
			version: 1, operation: "created",
		},
	}
	journal := NewSyncJournal(db)

	events, err := journal.MutateScopedIf(ctx, ownerID, mutations, func(_ context.Context) (bool, error) {
		return false, nil
	})
	if err != nil {
		t.Fatalf("skip unchanged mutation: %v", err)
	}

	if len(events) != 0 {
		t.Fatalf("unchanged mutation emitted %d events, want none", len(events))
	}

	for _, workspaceID := range []string{firstWorkspace, secondWorkspace} {
		events, head, err := journal.ReadAfter(ctx, ownerID, workspaceID, 0, 10)
		if err != nil {
			t.Fatalf("read empty journal for %s: %v", workspaceID, err)
		}

		if head != 0 || len(events) != 0 {
			t.Fatalf("no-op created journal state for %s: events=%d head=%d", workspaceID, len(events), head)
		}
	}

	events, err = journal.MutateScoped(ctx, ownerID, mutations, func(transactionCtx context.Context) error {
		now := time.Now().UTC()
		for _, mutation := range mutations {
			item := organizationItemDTO{
				ID: mutation.entityID, OwnerID: ownerID, WorkspaceID: mutation.workspaceID,
				ListID: "sync-scoped-test", Type: "task", Title: mutation.entityID,
				Version: mutation.version, CreatedAt: &now, UpdatedAt: &now,
			}
			if _, err := db.DB.Collection("organization_items").InsertOne(
				transactionCtx, item,
			); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		t.Fatalf("commit scoped mutation: %v", err)
	}

	if len(events) != 2 || events[0].WorkspaceID != firstWorkspace ||
		events[1].WorkspaceID != secondWorkspace {
		t.Fatalf("scoped events = %#v, want one event per workspace", events)
	}

	for index, workspaceID := range []string{firstWorkspace, secondWorkspace} {
		got, head, err := journal.ReadAfter(ctx, ownerID, workspaceID, 0, 10)
		if err != nil {
			t.Fatalf("read journal for %s: %v", workspaceID, err)
		}

		if head != 1 || len(got) != 1 || got[0].Seq != 1 ||
			got[0].WorkspaceID != workspaceID || got[0].EntityID != mutations[index].entityID {
			t.Fatalf("journal for %s = events %#v, head %d", workspaceID, got, head)
		}
	}

	if events[0].Operation != "created" || events[1].Operation != "created" {
		t.Errorf("scoped event operations = %q, %q, want created", events[0].Operation, events[1].Operation)
	}
}
