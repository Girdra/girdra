package github

import (
	"testing"
	"time"
)

func TestChecksStateKeepsTheLatestCheckOfEachName(t *testing.T) {
	cases := []struct {
		name   string
		checks []CheckRun
		want   string
	}{
		{"none", nil, "pending"},
		{"running", []CheckRun{{ID: 1, Name: "test", Status: "in_progress"}}, "pending"},
		{"failure wins", []CheckRun{
			{ID: 1, Name: "lint", Status: "completed", Conclusion: "success"},
			{ID: 2, Name: "test", Status: "completed", Conclusion: "failure"},
			{ID: 3, Name: "build", Status: "in_progress"},
		}, "failure"},
		{"re-run replaces the failed check", []CheckRun{
			{ID: 1, Name: "test", Status: "completed", Conclusion: "failure"},
			{ID: 4, Name: "test", Status: "completed", Conclusion: "success"},
			{ID: 2, Name: "lint", Status: "completed", Conclusion: "skipped"},
		}, "success"},
	}

	for _, tc := range cases {
		if got := ChecksState(tc.checks); got != tc.want {
			t.Errorf("%s: ChecksState = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRunJobsKeepsTheLatestAttempt(t *testing.T) {
	jobs := RunJobs([]ActionJob{
		{ID: 1, RunAttempt: 1, Name: "test", Status: "completed"},
		{
			ID:         2,
			RunAttempt: 2,
			Name:       "test",
			Status:     "in_progress",
			Steps:      []RunStep{{Name: "go", Status: "in_progress"}},
		},
	})

	if len(jobs) != 1 || jobs[0].Status != "in_progress" || len(jobs[0].Steps) != 1 {
		t.Fatalf("jobs = %+v", jobs)
	}
}

func TestDecodeActionsDeliveries(t *testing.T) {
	job, ok := DecodeActionJob(
		[]byte(
			`{"repository":{"full_name":"Acme/girdra"},"workflow_job":{"id":9,"run_id":3,"name":"test","status":"completed","conclusion":"success","html_url":"https://github.com/Acme/girdra/actions/runs/3/job/9","completed_at":"2026-11-26T10:00:00Z","steps":[{"name":"a","status":"completed"}]}}`,
		),
		"acme/girdra",
	)
	if !ok || job.ID != 9 || job.RunID != 3 || job.RunAttempt != 1 || len(job.Steps) != 1 ||
		!job.CompletedAt.Equal(time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("job = %+v ok = %v", job, ok)
	}

	if _, ok := DecodeActionJob(
		[]byte(`{"repository":{"full_name":"other/repo"},"workflow_job":{"id":9,"run_id":3}}`),
		"acme/girdra",
	); ok {
		t.Fatal("a job of another repository must be refused")
	}

	if _, ok := DecodeActionJob(
		[]byte(
			`{"repository":{"full_name":"Acme/girdra"},"workflow_job":{"id":9,"run_id":3,"html_url":"https://evil.test/x"}}`,
		),
		"acme/girdra",
	); ok {
		t.Fatal("a job pointing outside github.com must be refused")
	}

	check, ok := DecodeCheckRun(
		[]byte(
			`{"repository":{"full_name":"Acme/girdra"},"check_run":{"id":5,"head_sha":"abc","name":"test","status":"completed","conclusion":"failure"}}`,
		),
		"Acme/girdra",
	)
	if !ok || check.ID != 5 || check.HeadSHA != "abc" || check.Conclusion != "failure" {
		t.Fatalf("check = %+v ok = %v", check, ok)
	}

	push, ok := DecodePushEvent(
		[]byte(
			`{"ref":"refs/heads/main","after":"abc","repository":{"default_branch":"main"},"commits":[{"modified":["README.md"]},{"added":[".github/workflows/ci.yml"]}]}`,
		),
	)
	if !ok || !push.OnDefaultBranch() || !push.WorkflowChanged {
		t.Fatalf("push = %+v ok = %v", push, ok)
	}

	push, _ = DecodePushEvent(
		[]byte(
			`{"ref":"refs/heads/feature","repository":{"default_branch":"main"},"commits":[{"modified":["main.go"]}]}`,
		),
	)
	if push.OnDefaultBranch() || push.WorkflowChanged {
		t.Fatalf("feature push = %+v", push)
	}
}

func TestNextRunFromWorkflows(t *testing.T) {
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	workflows := []ActionWorkflow{
		{ID: 1, Name: "CI", State: "active", SchedulesKnown: true},
		{ID: 2, Name: "Nightly", State: "active", SchedulesKnown: true, Schedules: []string{"0 3 * * *"}},
		{ID: 3, Name: "Disabled", State: "disabled_manually", SchedulesKnown: true, Schedules: []string{"0 13 * * *"}},
	}

	next := NextRunFromWorkflows(workflows, nil, 0, now)
	if next == nil || next.WorkflowID != 2 || next.Estimated ||
		!next.At.Equal(time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("next = %+v", next)
	}

	if next := NextRunFromWorkflows(workflows, nil, 1, now); next != nil {
		t.Fatalf("CI has no schedule, next = %+v", next)
	}

	runs := []ActionRun{
		{ID: 2, WorkflowID: 4, Name: "Hourly", Event: "schedule", CreatedAt: now.Add(-time.Hour)},
		{ID: 1, WorkflowID: 4, Name: "Hourly", Event: "schedule", CreatedAt: now.Add(-2 * time.Hour)},
	}

	next = NextRunFromWorkflows([]ActionWorkflow{{ID: 4, Name: "Hourly", State: "active"}}, runs, 0, now)
	if next == nil || !next.Estimated || !next.At.Equal(now) && !next.At.After(now) {
		t.Fatalf("estimated next = %+v", next)
	}
}
