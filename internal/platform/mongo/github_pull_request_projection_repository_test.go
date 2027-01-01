package mongo

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
)

func TestGitHubPullRequestProjectionPersistsMergeCommitSHA(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	value := github.PullRequest{
		ID: "pull-1", OwnerID: "owner", WorkspaceID: "workspace", ConnectorID: "connector",
		Repository: "owner/repo", Number: 1, HeadSHA: "head-sha", MergeCommitSHA: "merge-sha",
		CreatedAt: now, UpdatedAt: now, SyncedAt: now,
	}

	got := githubPullRequestProjectionDocumentFromDomain(value).domain()
	if got.MergeCommitSHA != value.MergeCommitSHA {
		t.Fatalf("merge commit SHA = %q, want %q", got.MergeCommitSHA, value.MergeCommitSHA)
	}
}
