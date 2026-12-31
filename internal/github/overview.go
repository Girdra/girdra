package github

import (
	"strings"
	"time"
)

// Workflow is a GitHub Actions workflow of a repository.
type Workflow struct {
	ID    int64
	Name  string
	Path  string
	State string
	URL   string
}

// RunProgress counts the jobs and steps of a run that is not finished yet.
// GitHub does not expose a percentage: the steps already completed are the
// closest measure, the jobs are the fallback while steps are still unknown.
type RunProgress struct {
	CompletedJobs  int
	TotalJobs      int
	CompletedSteps int
	TotalSteps     int
	CurrentJob     string
	CurrentStep    string
}

// RunJob is the part of a workflow job needed to measure progress.
type RunJob struct {
	Name   string
	Status string
	Steps  []RunStep
}

type RunStep struct {
	Name   string
	Status string
}

// NextScheduledRun is the next occurrence of a workflow `schedule` trigger.
// Estimated is true when the workflow file could not be read and the date is
// extrapolated from the interval between the last scheduled runs.
type NextScheduledRun struct {
	At           time.Time
	Cron         string
	WorkflowID   int64
	WorkflowName string
	Estimated    bool
}

// ActionsOverview is what a list shows of a repository's Actions: the run in
// progress (or else the next scheduled one) and the last finished run.
type ActionsOverview struct {
	Current  *ActionRun
	Progress *RunProgress
	Latest   *ActionRun
	Next     *NextScheduledRun
}

// IsRunFinished reports whether GitHub considers the run done.
func IsRunFinished(run ActionRun) bool {
	return strings.EqualFold(run.Status, "completed")
}

// SelectRuns picks, among runs sorted newest first, the most recent run in
// progress and the most recent finished run, restricted to one workflow when
// workflowID is set.
func SelectRuns(runs []ActionRun, workflowID int64) (*ActionRun, *ActionRun) {
	var current, latest *ActionRun

	for index := range runs {
		run := runs[index]
		if workflowID > 0 && run.WorkflowID != workflowID {
			continue
		}

		if IsRunFinished(run) {
			if latest == nil {
				latest = &run
			}
		} else if current == nil {
			current = &run
		}

		if current != nil && latest != nil {
			break
		}
	}

	return current, latest
}

// MeasureProgress summarizes the jobs of a run in progress.
func MeasureProgress(jobs []RunJob) RunProgress {
	progress := RunProgress{TotalJobs: len(jobs)}

	for _, job := range jobs {
		if strings.EqualFold(job.Status, "completed") {
			progress.CompletedJobs++
		} else if progress.CurrentJob == "" && strings.EqualFold(job.Status, "in_progress") {
			progress.CurrentJob = job.Name
		}

		for _, step := range job.Steps {
			progress.TotalSteps++

			if strings.EqualFold(step.Status, "completed") {
				progress.CompletedSteps++
			} else if progress.CurrentStep == "" && strings.EqualFold(step.Status, "in_progress") {
				progress.CurrentStep = step.Name
			}
		}
	}

	return progress
}

// EstimateNextScheduledRun extrapolates the next scheduled run from the last
// two runs triggered by `schedule` (runs sorted newest first): used when the
// workflow file, and so its cron, cannot be read.
func EstimateNextScheduledRun(runs []ActionRun, workflowID int64, now time.Time) *NextScheduledRun {
	var scheduled []ActionRun

	for _, run := range runs {
		if run.Event != "schedule" || (workflowID > 0 && run.WorkflowID != workflowID) {
			continue
		}

		if len(scheduled) > 0 && scheduled[0].WorkflowID != run.WorkflowID {
			continue
		}

		scheduled = append(scheduled, run)
		if len(scheduled) == 2 {
			break
		}
	}

	if len(scheduled) < 2 {
		return nil
	}

	interval := scheduled[0].CreatedAt.Sub(scheduled[1].CreatedAt)
	if interval < time.Minute {
		return nil
	}

	next := scheduled[0].CreatedAt.Add(interval)
	if !next.After(now) {
		next = next.Add((now.Sub(next)/interval + 1) * interval)
	}

	return &NextScheduledRun{
		At: next.UTC(), WorkflowID: scheduled[0].WorkflowID, WorkflowName: scheduled[0].Name, Estimated: true,
	}
}
