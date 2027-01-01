package mongo

import (
	"context"
	"errors"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

func TestInboxPreferencesMongoScopeAndOptimisticVersion(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repository := NewNotificationRepository(db)
	if _, err := db.DB.Collection("inbox_preferences").
		Indexes().
		CreateMany(ctx, inboxPreferencesIndexes()); err != nil {
		t.Fatal(err)
	}

	first, err := repository.GetPreferences(ctx, "owner@example.com", "workspace-a")
	if err != nil {
		t.Fatal(err)
	}

	second, err := repository.GetPreferences(ctx, "owner@example.com", "workspace-b")
	if err != nil {
		t.Fatal(err)
	}

	if first.Version != 1 || second.Version != 1 || first.WorkspaceID == second.WorkspaceID {
		t.Fatalf("workspace defaults are not isolated: first=%+v second=%+v", first, second)
	}

	first.Sort = "oldest"

	updated, err := repository.UpdatePreferences(ctx, first, 1)
	if err != nil || updated.Version != 2 {
		t.Fatalf("update = %+v, %v; want version 2", updated, err)
	}

	if _, err := repository.UpdatePreferences(ctx, first, 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale update error = %v, want conflict", err)
	}

	otherOwner, err := repository.GetPreferences(context.Background(), "other@example.com", "workspace-a")
	if err != nil || otherOwner.Sort != "newest" {
		t.Fatalf("owner preferences leaked: %+v, %v", otherOwner, err)
	}
}
