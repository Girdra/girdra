package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/calendar"
	"go.girdra.dev/girdra/internal/domain"
)

func TestCalendarFeedsMongoTokenHashAndOptimisticVersion(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if _, err := db.DB.Collection(calendarFeedsCollection).
		Indexes().
		CreateMany(ctx, calendarFeedIndexes()); err != nil {
		t.Fatal(err)
	}

	repository := NewCalendarFeedRepository(db)

	first, err := repository.GetFeed(ctx, "owner@example.com")
	if err != nil || first.Version != 1 || first.Active() || len(first.ListIDs) != 0 {
		t.Fatalf("default feed = %+v, %v", first, err)
	}

	// Two feeds without token must not collide on the partial unique index.
	if _, err = repository.GetFeed(ctx, "other@example.com"); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	first.ListIDs = []string{"travaux"}
	first.TokenHash, first.TokenHint, first.TokenCreatedAt = "hash-1", "abcd", &now

	updated, err := repository.UpdateFeed(ctx, first, 1)
	if err != nil || updated.Version != 2 || updated.TokenHash != "hash-1" || updated.ListIDs[0] != "travaux" {
		t.Fatalf("update = %+v, %v", updated, err)
	}

	if _, err = repository.UpdateFeed(ctx, first, 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale update error = %v", err)
	}

	found, err := repository.FindFeedByTokenHash(ctx, "hash-1")
	if err != nil || found.UserID != "owner@example.com" {
		t.Fatalf("find = %+v, %v", found, err)
	}

	updated.TokenHash, updated.TokenHint, updated.TokenCreatedAt = "", "", nil

	revoked, err := repository.UpdateFeed(ctx, updated, 2)
	if err != nil || revoked.Active() || revoked.TokenCreatedAt != nil {
		t.Fatalf("revoke = %+v, %v", revoked, err)
	}

	if _, err = repository.FindFeedByTokenHash(ctx, "hash-1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("revoked token error = %v", err)
	}

	var _ calendar.Repository = repository
}
