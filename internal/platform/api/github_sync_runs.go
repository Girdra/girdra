package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/message"
)

// A GitHub synchronization reads hundreds of Issues, Pull Requests, reviews and
// checks. It cannot fit in the 30 s budget of the reverse proxy, so the manual
// endpoints only start a run and the interface follows it through its status.
const githubSyncRunTimeout = 30 * time.Minute

const (
	githubSyncKindIssues    = "issues"
	githubSyncKindReconcile = "reconcile"

	githubSyncIdle      = "idle"
	githubSyncRunning   = "running"
	githubSyncSucceeded = "succeeded"
	githubSyncPartial   = "partial"
	githubSyncFailed    = "failed"
)

// githubSyncReport accumulates the outcome of one synchronization. Errors are
// collected per repository or Pull Request so that one failure never hides the
// rest of the synchronization.
type githubSyncReport struct {
	IssuesCreated       int
	IssuesUpdated       int
	IssuesSkipped       int
	PullRequests        int
	PullRequestsSkipped int
	ActionRuns          int
	Errors              []githubSyncFailure
}

type githubSyncFailure struct {
	Repository string
	Detail     message.Detail
}

func (r *githubSyncReport) fail(repository string, err error) {
	r.Errors = append(r.Errors, githubSyncFailure{Repository: repository, Detail: message.DetailOf(err)})
}

type githubSyncRun struct {
	Kind       string
	Repository string
	Status     string
	StartedAt  time.Time
	FinishedAt time.Time
	Report     githubSyncReport
}

// githubSyncRuns keeps the last run of each connector in memory: one Girdra user
// runs a single API replica, and a lost status after a restart only means the
// next run starts from scratch, every write being idempotent.
type githubSyncRuns struct {
	mu     sync.Mutex
	values map[string]githubSyncRun
}

func (r *githubSyncRuns) begin(connectorID, kind, repository string, now time.Time) (githubSyncRun, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.values == nil {
		r.values = map[string]githubSyncRun{}
	}

	if current, ok := r.values[connectorID]; ok && current.Status == githubSyncRunning {
		return current, false
	}

	run := githubSyncRun{
		Kind: kind, Repository: repository, Status: githubSyncRunning, StartedAt: now.UTC(),
	}
	r.values[connectorID] = run

	return run, true
}

func (r *githubSyncRuns) finish(connectorID string, report githubSyncReport, failed bool, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()

	run := r.values[connectorID]
	run.Report, run.FinishedAt = report, now.UTC()

	switch {
	case failed:
		run.Status = githubSyncFailed
	case len(report.Errors) > 0:
		run.Status = githubSyncPartial
	default:
		run.Status = githubSyncSucceeded
	}

	r.values[connectorID] = run
}

func (r *githubSyncRuns) get(connectorID string) (githubSyncRun, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	run, ok := r.values[connectorID]

	return run, ok
}

type githubSyncRunDTO struct {
	Kind                string                    `json:"kind,omitempty"`
	Repository          string                    `json:"repository,omitempty"`
	Status              string                    `json:"status"`
	StartedAt           string                    `json:"startedAt,omitempty"`
	FinishedAt          string                    `json:"finishedAt,omitempty"`
	IssuesCreated       int                       `json:"issuesCreated"`
	IssuesUpdated       int                       `json:"issuesUpdated"`
	IssuesSkipped       int                       `json:"issuesSkipped"`
	PullRequests        int                       `json:"pullRequests"`
	PullRequestsSkipped int                       `json:"pullRequestsSkipped"`
	ActionRuns          int                       `json:"actionRuns"`
	Errors              []githubSyncRunFailureDTO `json:"errors"`
	// Created and Skipped keep the historical answer of sync-issues.
	Created *int `json:"created,omitempty"`
	Skipped *int `json:"skipped,omitempty"`
}

type githubSyncRunFailureDTO struct {
	Repository string `json:"repository,omitempty"`
	message.Detail
}

func githubSyncRunView(run githubSyncRun) githubSyncRunDTO {
	errors := make([]githubSyncRunFailureDTO, 0, len(run.Report.Errors))
	for _, failure := range run.Report.Errors {
		errors = append(errors, githubSyncRunFailureDTO{Repository: failure.Repository, Detail: failure.Detail})
	}

	result := githubSyncRunDTO{
		Kind: run.Kind, Repository: run.Repository, Status: run.Status,
		IssuesCreated: run.Report.IssuesCreated, IssuesUpdated: run.Report.IssuesUpdated,
		IssuesSkipped: run.Report.IssuesSkipped,
		PullRequests:  run.Report.PullRequests, PullRequestsSkipped: run.Report.PullRequestsSkipped,
		ActionRuns: run.Report.ActionRuns, Errors: errors,
	}
	if !run.StartedAt.IsZero() {
		result.StartedAt = run.StartedAt.UTC().Format(time.RFC3339)
	}

	if !run.FinishedAt.IsZero() {
		result.FinishedAt = run.FinishedAt.UTC().Format(time.RFC3339)
	}

	return result
}

// startGitHubSync runs work detached from the HTTP request, so a proxy timeout
// or a closed tab no longer interrupts a synchronization half-way. A second
// request while a run is in progress returns that run instead of starting one.
func (h *Handler) startGitHubSync(
	ctx context.Context,
	connectorID, kind, repository string,
	work func(context.Context) (githubSyncReport, error),
) githubSyncRun {
	run, started := h.githubRuns.begin(connectorID, kind, repository, nowUTC())
	if !started {
		return run
	}

	background, cancel := context.WithTimeout(context.WithoutCancel(ctx), githubSyncRunTimeout)

	go func() {
		defer cancel()

		report, err := work(background)
		if err != nil {
			report.fail(repository, err)
		}

		for _, failure := range report.Errors {
			h.saveGitHubSyncError(background, connectorID, failure.Repository, failure.Detail)
		}

		h.githubRuns.finish(connectorID, report, err != nil, nowUTC())
	}()

	return run
}

type githubSyncStatusInput struct {
	ID string `path:"id"`
}

type githubSyncStatusOutput struct {
	Body githubSyncRunDTO
}

func (h *Handler) getGitHubSyncStatus(
	ctx context.Context,
	in *githubSyncStatusInput,
) (*githubSyncStatusOutput, error) {
	if _, _, _, err := h.githubConnectorContext(ctx, in.ID); err != nil {
		return nil, err
	}

	run, ok := h.githubRuns.get(in.ID)
	if !ok {
		return &githubSyncStatusOutput{Body: githubSyncRunView(githubSyncRun{Status: githubSyncIdle})}, nil
	}

	return &githubSyncStatusOutput{Body: githubSyncRunView(run)}, nil
}

func registerGitHubSyncStatus(api huma.API, h *Handler) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/{id}/github/sync-status",
		"get-github-sync-status",
		h.getGitHubSyncStatus,
	)
}
