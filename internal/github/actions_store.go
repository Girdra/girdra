package github

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"
)

// The GitHub Actions read model is stored locally: webhooks (workflow_run,
// workflow_job, check_run) keep it current and the recurring reconciliation
// fills what a missed delivery left out. The lists read this store only, so
// showing a run never waits for the GitHub API.

// ActionJob is a job of a workflow run with its steps.
type ActionJob struct {
	ID          int64
	RunID       int64
	RunAttempt  int
	Repository  string
	Name        string
	Status      string
	Conclusion  string
	URL         string
	Steps       []RunStep
	StartedAt   time.Time
	CompletedAt time.Time
}

// ActionWorkflow is a workflow definition with the cron of its `schedule`
// trigger. SchedulesKnown is false when the workflow file could not be read
// (missing `contents: read`), the next run is then estimated.
type ActionWorkflow struct {
	ID             int64
	Name           string
	Path           string
	State          string
	URL            string
	Schedules      []string
	SchedulesKnown bool
}

// ActionWorkflows is the workflow catalog of one repository as last read
// from GitHub. A zero SyncedAt means the repository was never synchronized.
type ActionWorkflows struct {
	Repository string
	Workflows  []ActionWorkflow
	SyncedAt   time.Time
}

// CheckRun is one check of a commit, used to project the checks state of the
// Pull Requests whose head is that commit.
type CheckRun struct {
	ID          int64
	Repository  string
	HeadSHA     string
	Name        string
	Status      string
	Conclusion  string
	URL         string
	StartedAt   time.Time
	CompletedAt time.Time
}

// ActionStore persists the Actions read model of an owner. Saves are
// idempotent and never move a run, job or check backwards.
type ActionStore interface {
	SaveRun(ctx context.Context, owner string, run ActionRun) error
	SaveJob(ctx context.Context, owner string, job ActionJob) error
	SaveCheckRun(ctx context.Context, owner string, check CheckRun) error
	SaveWorkflows(ctx context.Context, owner string, workflows ActionWorkflows) error
	// ListRuns returns the newest runs first; a positive workflowID keeps
	// only the runs of that workflow.
	ListRuns(ctx context.Context, owner, repository string, workflowID int64, limit int) ([]ActionRun, error)
	ListJobs(ctx context.Context, owner string, runID int64) ([]ActionJob, error)
	GetWorkflows(ctx context.Context, owner, repository string) (ActionWorkflows, error)
	ListCheckRuns(ctx context.Context, owner, repository, headSHA string) ([]CheckRun, error)
}

// statusRank orders the lifecycle GitHub reports for runs, jobs and checks:
// an older delivery never brings a completed job back to in progress.
func statusRank(status string) int {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed":
		return 3
	case "in_progress":
		return 2
	case "queued", "waiting", checksPending, "requested":
		return 1
	default:
		return 0
	}
}

// StatusRank is exported for the persistence layer's monotonic writes.
func StatusRank(status string) int {
	return statusRank(status)
}

// RunJobs converts the jobs of the latest attempt of a run for MeasureProgress.
func RunJobs(jobs []ActionJob) []RunJob {
	latest := 0
	for _, job := range jobs {
		latest = max(latest, job.RunAttempt)
	}

	result := make([]RunJob, 0, len(jobs))

	for _, job := range jobs {
		if job.RunAttempt != latest {
			continue
		}

		result = append(result, RunJob{Name: job.Name, Status: job.Status, Steps: slices.Clone(job.Steps)})
	}

	return result
}

const checksPending = "pending"

// ChecksState aggregates the checks of one commit: pending while one runs,
// failure as soon as one finished badly, success when all passed.
func ChecksState(checks []CheckRun) string {
	if len(checks) == 0 {
		return checksPending
	}

	latest := make(map[string]CheckRun, len(checks))

	for _, check := range checks {
		key := check.Name
		if key == "" {
			key = strings.TrimSpace(check.URL)
		}

		if current, ok := latest[key]; !ok || check.ID > current.ID {
			latest[key] = check
		}
	}

	pending := false

	for _, check := range latest {
		if !strings.EqualFold(check.Status, "completed") {
			pending = true

			continue
		}

		switch strings.ToLower(check.Conclusion) {
		case "success", "neutral", "skipped":
		default:
			return "failure"
		}
	}

	if pending {
		return checksPending
	}

	return "success"
}

func isGitHubURL(raw string) bool {
	if raw == "" {
		return true
	}

	parsed, err := url.Parse(raw)

	return err == nil && parsed.Scheme == "https" && strings.EqualFold(parsed.Host, "github.com") &&
		parsed.User == nil
}

func parseGitHubTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}

	return parsed.UTC()
}

// DecodeActionJob reads a workflow_job delivery.
func DecodeActionJob(payload []byte, repository string) (ActionJob, bool) {
	var value struct {
		Repo struct {
			FullName string `json:"full_name"` //nolint:tagliatelle // GitHub external payload.
		} `json:"repository"`
		Job struct {
			ID          int64  `json:"id"`
			RunID       int64  `json:"run_id"`      //nolint:tagliatelle // GitHub external payload.
			RunAttempt  int    `json:"run_attempt"` //nolint:tagliatelle // GitHub external payload.
			Name        string `json:"name"`
			Status      string `json:"status"`
			Conclusion  string `json:"conclusion"`
			URL         string `json:"html_url"`     //nolint:tagliatelle // GitHub external payload.
			StartedAt   string `json:"started_at"`   //nolint:tagliatelle // GitHub external payload.
			CompletedAt string `json:"completed_at"` //nolint:tagliatelle // GitHub external payload.
			Steps       []struct {
				Name       string `json:"name"`
				Status     string `json:"status"`
				Conclusion string `json:"conclusion"`
			} `json:"steps"`
		} `json:"workflow_job"` //nolint:tagliatelle // GitHub external payload.
	}

	if json.Unmarshal(payload, &value) != nil || value.Job.ID < 1 || value.Job.RunID < 1 ||
		!strings.EqualFold(value.Repo.FullName, repository) || !isGitHubURL(value.Job.URL) {
		return ActionJob{}, false
	}

	job := ActionJob{
		ID: value.Job.ID, RunID: value.Job.RunID, RunAttempt: max(value.Job.RunAttempt, 1),
		Repository: value.Repo.FullName, Name: value.Job.Name, Status: value.Job.Status,
		Conclusion: value.Job.Conclusion, URL: value.Job.URL,
		StartedAt: parseGitHubTime(value.Job.StartedAt), CompletedAt: parseGitHubTime(value.Job.CompletedAt),
	}
	for _, step := range value.Job.Steps {
		job.Steps = append(job.Steps, RunStep{Name: step.Name, Status: step.Status})
	}

	return job, true
}

// DecodeCheckRun reads a check_run delivery.
func DecodeCheckRun(payload []byte, repository string) (CheckRun, bool) {
	var value struct {
		Repo struct {
			FullName string `json:"full_name"` //nolint:tagliatelle // GitHub external payload.
		} `json:"repository"`
		Check struct {
			ID          int64  `json:"id"`
			HeadSHA     string `json:"head_sha"` //nolint:tagliatelle // GitHub external payload.
			Name        string `json:"name"`
			Status      string `json:"status"`
			Conclusion  string `json:"conclusion"`
			URL         string `json:"html_url"`     //nolint:tagliatelle // GitHub external payload.
			StartedAt   string `json:"started_at"`   //nolint:tagliatelle // GitHub external payload.
			CompletedAt string `json:"completed_at"` //nolint:tagliatelle // GitHub external payload.
		} `json:"check_run"` //nolint:tagliatelle // GitHub external payload.
	}

	if json.Unmarshal(payload, &value) != nil || value.Check.ID < 1 ||
		strings.TrimSpace(value.Check.HeadSHA) == "" ||
		!strings.EqualFold(value.Repo.FullName, repository) || !isGitHubURL(value.Check.URL) {
		return CheckRun{}, false
	}

	return CheckRun{
		ID: value.Check.ID, Repository: value.Repo.FullName, HeadSHA: value.Check.HeadSHA,
		Name: value.Check.Name, Status: value.Check.Status, Conclusion: value.Check.Conclusion,
		URL: value.Check.URL, StartedAt: parseGitHubTime(value.Check.StartedAt),
		CompletedAt: parseGitHubTime(value.Check.CompletedAt),
	}, true
}

// PushEvent is the part of a push delivery Girdra uses: the branch, the head
// commit and whether a workflow definition changed.
type PushEvent struct {
	Ref             string
	DefaultBranch   string
	After           string
	WorkflowChanged bool
}

func DecodePushEvent(payload []byte) (PushEvent, bool) {
	var value struct {
		Ref        string `json:"ref"`
		After      string `json:"after"`
		Repository struct {
			DefaultBranch string `json:"default_branch"` //nolint:tagliatelle // GitHub external payload.
		} `json:"repository"`
		Commits []struct {
			Added    []string `json:"added"`
			Removed  []string `json:"removed"`
			Modified []string `json:"modified"`
		} `json:"commits"`
	}

	if json.Unmarshal(payload, &value) != nil || value.Ref == "" {
		return PushEvent{}, false
	}

	event := PushEvent{Ref: value.Ref, DefaultBranch: value.Repository.DefaultBranch, After: value.After}

	for _, commit := range value.Commits {
		for _, files := range [][]string{commit.Added, commit.Removed, commit.Modified} {
			for _, file := range files {
				if strings.HasPrefix(file, ".github/workflows/") {
					event.WorkflowChanged = true
				}
			}
		}
	}

	return event, true
}

// OnDefaultBranch reports whether the push updated the default branch, the
// only one whose workflow files define the schedules.
func (e PushEvent) OnDefaultBranch() bool {
	return e.DefaultBranch != "" && e.Ref == "refs/heads/"+e.DefaultBranch
}

// NextRunFromWorkflows returns the earliest cron occurrence of the active
// workflows (or of the pinned one). Without any readable workflow file it
// falls back to the interval between the last scheduled runs.
func NextRunFromWorkflows(
	workflows []ActionWorkflow,
	runs []ActionRun,
	workflowID int64,
	now time.Time,
) *NextScheduledRun {
	var (
		best       *NextScheduledRun
		unreadable bool
	)

	for _, workflow := range workflows {
		if (workflowID > 0 && workflow.ID != workflowID) || workflow.State != "active" {
			continue
		}

		if !workflow.SchedulesKnown {
			unreadable = true

			continue
		}

		at, expression, ok := NextCronRun(workflow.Schedules, now)
		if ok && (best == nil || at.Before(best.At)) {
			best = &NextScheduledRun{At: at, Cron: expression, WorkflowID: workflow.ID, WorkflowName: workflow.Name}
		}
	}

	if best == nil && (unreadable || len(workflows) == 0) {
		return EstimateNextScheduledRun(runs, workflowID, now)
	}

	return best
}
