package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
)

func TestGitHubIssueLinkRepositoryUpdateUsesVersionCAS(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repository := NewGitHubIssueLinkRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)

	link, err := github.NewIssueLink(
		"owner", "workspace", "item", "connector", "org/repo", 7,
		"node", "Original", "https://github.com/org/repo/issues/7", "open", now,
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := repository.Create(ctx, link); err != nil {
		t.Fatal(err)
	}

	current := link
	current.IssueTitle = "Latest"
	current.SourceUpdatedAt = now.Add(time.Minute)
	current.Version++

	current.UpdatedAt = now.Add(time.Minute)
	if err := repository.Update(ctx, current, link.Version); err != nil {
		t.Fatal(err)
	}

	stale := link
	stale.IssueTitle = "Stale"

	stale.Version++
	if err := repository.Update(ctx, stale, link.Version); !errors.Is(err, github.ErrIssueLinkConflict) {
		t.Fatalf("stale CAS error = %v, want conflict", err)
	}

	stored, err := repository.GetByIssue(ctx, link.OwnerID, link.Repository, link.IssueNumber)
	if err != nil || stored.IssueTitle != "Latest" || stored.Version != 2 {
		t.Fatalf("stored link = %#v, err=%v", stored, err)
	}
}
