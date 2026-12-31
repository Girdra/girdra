package github

import (
	"testing"
	"time"
)

func TestSelectRunsKeepsNewestCurrentAndFinishedRunOfWorkflow(t *testing.T) {
	runs := []ActionRun{
		{ID: 5, WorkflowID: 2, Status: "in_progress"},
		{ID: 4, WorkflowID: 1, Status: "queued"},
		{ID: 3, WorkflowID: 1, Status: "completed", Conclusion: "success"},
		{ID: 2, WorkflowID: 2, Status: "completed", Conclusion: "failure"},
	}

	current, latest := SelectRuns(runs, 0)
	if current == nil || current.ID != 5 || latest == nil || latest.ID != 3 {
		t.Fatalf("all workflows = %v %v", current, latest)
	}

	current, latest = SelectRuns(runs, 2)
	if current == nil || current.ID != 5 || latest == nil || latest.ID != 2 {
		t.Fatalf("workflow 2 = %v %v", current, latest)
	}

	current, latest = SelectRuns(runs[2:3], 1)
	if current != nil || latest == nil || latest.ID != 3 {
		t.Fatalf("finished only = %v %v", current, latest)
	}
}

func TestMeasureProgressCountsJobsAndSteps(t *testing.T) {
	progress := MeasureProgress([]RunJob{
		{Name: "lint", Status: "completed", Steps: []RunStep{{Name: "a", Status: "completed"}}},
		{Name: "test", Status: "in_progress", Steps: []RunStep{
			{
				Name:   "checkout",
				Status: "completed",
			},
			{Name: "go test", Status: "in_progress"},
			{Name: "upload", Status: "queued"},
		}},
		{Name: "build", Status: "queued"},
	})

	if progress.CompletedJobs != 1 || progress.TotalJobs != 3 || progress.CompletedSteps != 2 ||
		progress.TotalSteps != 4 || progress.CurrentJob != "test" || progress.CurrentStep != "go test" {
		t.Fatalf("progress = %+v", progress)
	}
}

func TestEstimateNextScheduledRunExtrapolatesInterval(t *testing.T) {
	base := time.Date(2026, 11, 23, 3, 0, 0, 0, time.UTC)
	runs := []ActionRun{
		{ID: 9, WorkflowID: 1, Name: "Coverage", Event: "push", CreatedAt: base.Add(30 * time.Hour)},
		{ID: 8, WorkflowID: 1, Name: "Coverage", Event: "schedule", CreatedAt: base.Add(24 * time.Hour)},
		{ID: 7, WorkflowID: 1, Name: "Coverage", Event: "schedule", CreatedAt: base},
	}

	now := base.Add(3*24*time.Hour + time.Hour)

	next := EstimateNextScheduledRun(runs, 0, now)
	if next == nil || !next.Estimated || next.WorkflowName != "Coverage" ||
		!next.At.Equal(base.Add(4*24*time.Hour)) {
		t.Fatalf("next = %+v", next)
	}

	if EstimateNextScheduledRun(runs, 2, now) != nil {
		t.Fatal("another workflow has no scheduled history")
	}
}
