package mongo

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
)

func TestGitHubActionsRepositoryNeverMovesBackwards(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if err := db.ensureIndexes(ctx); err != nil {
		t.Fatal(err)
	}

	repository := NewGitHubActionsRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)

	completed := github.ActionRun{
		ID: 12, WorkflowID: 1, Repository: "Acme/girdra", Name: "CI", RunNumber: 3,
		Status: "completed", Conclusion: "success", CreatedAt: now.Add(-time.Minute), UpdatedAt: now,
	}
	stale := completed
	stale.Status, stale.Conclusion, stale.UpdatedAt = "in_progress", "", now.Add(-30*time.Second)

	for _, run := range []github.ActionRun{completed, stale} {
		if err := repository.SaveRun(ctx, "owner", run); err != nil {
			t.Fatal(err)
		}
	}

	runs, err := repository.ListRuns(ctx, "owner", "acme/girdra", 1, 10)
	if err != nil || len(runs) != 1 || runs[0].Status != "completed" {
		t.Fatalf("runs = %+v err = %v", runs, err)
	}

	job := github.ActionJob{
		ID:         5,
		RunID:      12,
		RunAttempt: 1,
		Repository: "Acme/girdra",
		Name:       "test",
		Status:     "completed",
	}
	queued := job
	queued.Status = "queued"

	for _, value := range []github.ActionJob{job, queued} {
		if err := repository.SaveJob(ctx, "owner", value); err != nil {
			t.Fatal(err)
		}
	}

	jobs, err := repository.ListJobs(ctx, "owner", 12)
	if err != nil || len(jobs) != 1 || jobs[0].Status != "completed" {
		t.Fatalf("jobs = %+v err = %v", jobs, err)
	}

	check := github.CheckRun{
		ID:         9,
		Repository: "Acme/girdra",
		HeadSHA:    "abc",
		Name:       "test",
		Status:     "completed",
		Conclusion: "failure",
	}
	if err := repository.SaveCheckRun(ctx, "owner", check); err != nil {
		t.Fatal(err)
	}

	checks, err := repository.ListCheckRuns(ctx, "owner", "acme/girdra", "abc")
	if err != nil || len(checks) != 1 || github.ChecksState(checks) != "failure" {
		t.Fatalf("checks = %+v err = %v", checks, err)
	}

	empty, err := repository.GetWorkflows(ctx, "owner", "acme/girdra")
	if err != nil || !empty.SyncedAt.IsZero() {
		t.Fatalf("workflows before sync = %+v err = %v", empty, err)
	}

	catalog := github.ActionWorkflows{
		Repository: "acme/girdra",
		SyncedAt:   now,
		Workflows: []github.ActionWorkflow{
			{ID: 1, Name: "CI", State: "active", Schedules: []string{"0 3 * * *"}, SchedulesKnown: true},
		},
	}
	older := github.ActionWorkflows{Repository: "acme/girdra", SyncedAt: now.Add(-time.Hour)}

	for _, value := range []github.ActionWorkflows{catalog, older} {
		if err := repository.SaveWorkflows(ctx, "owner", value); err != nil {
			t.Fatal(err)
		}
	}

	stored, err := repository.GetWorkflows(ctx, "owner", "Acme/girdra")
	if err != nil || len(stored.Workflows) != 1 || stored.Workflows[0].Schedules[0] != "0 3 * * *" {
		t.Fatalf("workflows = %+v err = %v", stored, err)
	}
}
