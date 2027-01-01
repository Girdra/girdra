package mongo

import (
	"context"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/live"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestReconcileWorkspaceEmitsRefetchForUnjournaledWritesAndRevokesMovedItems(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	t.Cleanup(cleanup)

	ownerID, workspaceID := "sync-reconcile-owner", "sync-reconcile-space"
	secondWorkspaceID := "sync-reconcile-space-2"

	lists := db.DB.Collection("organization_lists")
	for _, list := range []bson.M{
		{"id": "sync-reconcile-list", "owner_id": ownerID, "space_id": workspaceID},
		{"id": "sync-reconcile-list-2", "owner_id": ownerID, "space_id": secondWorkspaceID},
	} {
		if _, err := lists.InsertOne(ctx, list); err != nil {
			t.Fatalf("insert organization list: %v", err)
		}
	}

	now := time.Now().UTC().Truncate(time.Millisecond)

	items := db.DB.Collection("organization_items")
	if _, err := items.InsertOne(ctx, bson.M{
		"id": "sync-reconcile-item", "owner_id": ownerID, "workspace_id": workspaceID,
		"list_id": "sync-reconcile-list", "type": "task", "title": "Legacy write",
		"version": uint64(1), "created_at": now, "updated_at": now, "archived_at": nil,
	}); err != nil {
		t.Fatalf("insert item written by older replica: %v", err)
	}

	journal := NewSyncJournal(db)
	since := now.Add(-time.Hour)

	reconciled, err := journal.ReconcileWorkspace(ctx, ownerID, workspaceID, since)
	if err != nil {
		t.Fatalf("reconcile first legacy write: %v", err)
	}

	if len(reconciled) != 1 || reconciled[0] != "sync-reconcile-item" {
		t.Fatalf("first reconciliation returned %v, want the changed item", reconciled)
	}

	assertReconciliationEvent(t, ctx, journal, ownerID, workspaceID, 1, 1, "refetch")

	reconciled, err = journal.ReconcileWorkspace(ctx, ownerID, workspaceID, since)
	if err != nil {
		t.Fatalf("repeat reconciliation: %v", err)
	}

	if len(reconciled) != 0 {
		t.Fatalf("repeat reconciliation emitted duplicate events: %v", reconciled)
	}

	updatedAt := now.Add(time.Minute)
	if _, err := items.UpdateOne(ctx, bson.M{
		"id": "sync-reconcile-item", "owner_id": ownerID, "version": uint64(1),
	}, bson.M{"$set": bson.M{
		"title": "Another legacy write", "version": uint64(2), "updated_at": updatedAt,
	}}); err != nil {
		t.Fatalf("simulate another old-replica write: %v", err)
	}

	reconciled, err = journal.ReconcileWorkspace(ctx, ownerID, workspaceID, since)
	if err != nil {
		t.Fatalf("reconcile second legacy write: %v", err)
	}

	if len(reconciled) != 1 || reconciled[0] != "sync-reconcile-item" {
		t.Fatalf("second reconciliation returned %v, want the changed item", reconciled)
	}

	assertReconciliationEvent(t, ctx, journal, ownerID, workspaceID, 2, 2, "refetch")

	updatedAt = now.Add(2 * time.Minute)

	_, err = journal.Mutate(
		ctx, ownerID, workspaceID, "item", "sync-reconcile-item", 3, "updated", "",
		func(transactionCtx context.Context) error {
			result, updateErr := items.UpdateOne(transactionCtx, bson.M{
				"id": "sync-reconcile-item", "owner_id": ownerID, "version": uint64(2),
			}, bson.M{"$set": bson.M{
				"title": "Journaled write", "version": uint64(3), "updated_at": updatedAt,
			}})
			if updateErr != nil {
				return mapError(updateErr)
			}

			if result.MatchedCount == 0 {
				return live.ErrInvalidJournalEvent
			}

			return nil
		},
	)
	if err != nil {
		t.Fatalf("apply journaled write: %v", err)
	}

	reconciled, err = journal.ReconcileWorkspace(ctx, ownerID, workspaceID, since)
	if err != nil {
		t.Fatalf("reconcile after journaled write: %v", err)
	}

	if len(reconciled) != 0 {
		t.Fatalf("journaled write generated a duplicate refetch: %v", reconciled)
	}

	if _, err := items.UpdateOne(ctx, bson.M{
		"id": "sync-reconcile-item", "owner_id": ownerID, "version": uint64(3),
	}, bson.M{"$set": bson.M{
		"list_id": "sync-reconcile-list-2", "workspace_id": secondWorkspaceID,
		"version": uint64(4), "updated_at": now.Add(3 * time.Minute),
	}}); err != nil {
		t.Fatalf("simulate moving item with an old replica: %v", err)
	}

	reconciled, err = journal.ReconcileWorkspace(ctx, ownerID, workspaceID, since)
	if err != nil {
		t.Fatalf("reconcile removed workspace membership: %v", err)
	}

	if len(reconciled) != 1 || reconciled[0] != "sync-reconcile-item" {
		t.Fatalf("scope reconciliation returned %v, want the moved item", reconciled)
	}

	assertReconciliationEvent(
		t, ctx, journal, ownerID, workspaceID, 4, 4, "scope_revoked",
	)

	reconciled, err = journal.ReconcileWorkspace(ctx, ownerID, secondWorkspaceID, since)
	if err != nil {
		t.Fatalf("reconcile new workspace membership: %v", err)
	}

	if len(reconciled) != 1 || reconciled[0] != "sync-reconcile-item" {
		t.Fatalf("new-scope reconciliation returned %v, want the moved item", reconciled)
	}

	assertReconciliationEvent(
		t, ctx, journal, ownerID, secondWorkspaceID, 1, 4, "refetch",
	)
}

func assertReconciliationEvent(
	t *testing.T,
	ctx context.Context,
	journal *SyncJournal,
	ownerID, workspaceID string,
	wantSeq uint64,
	wantVersion uint64,
	wantOperation string,
) {
	t.Helper()

	events, head, err := journal.ReadAfter(ctx, ownerID, workspaceID, wantSeq-1, 10)
	if err != nil {
		t.Fatalf("read reconciliation event: %v", err)
	}

	if head != wantSeq || len(events) != 1 {
		t.Fatalf("reconciliation events=%#v head=%d, want one event at %d", events, head, wantSeq)
	}

	event := events[0]
	if event.Seq != wantSeq || event.Entity != "item" || event.EntityID != "sync-reconcile-item" ||
		event.Version != wantVersion || event.Operation != wantOperation {
		t.Fatalf(
			"reconciliation event = %#v, want seq=%d item=%q version=%d op=%q",
			event, wantSeq, "sync-reconcile-item", wantVersion, wantOperation,
		)
	}
}
