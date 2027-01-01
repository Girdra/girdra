package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/live"
	"go.girdra.dev/girdra/internal/message"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
)

// githubActionsRunsPage is the number of recent runs read per repository by
// the reconciliation: enough to rebuild the current, latest and scheduled runs.
const (
	githubActionsRunsPage = 30
	// githubActionsWorkflowFiles bounds the workflow files read to know their
	// cron: one GitHub call each.
	githubActionsWorkflowFiles = 10
	// githubActionsWorkflowRunsPage is read per workflow, so a pinned workflow
	// that rarely runs still shows its last run.
	githubActionsWorkflowRunsPage = 5
	githubStateClosed             = "closed"
)

func ConfigureGitHubActions(h *Handler, store github.ActionStore) {
	h.githubActions = store
}

// ApplyGitHubWebhook projects one recorded delivery into the local read
// models with the same rules as the synchronization. The processor retries a
// delivery whose projection returns an error; a configuration problem is
// recorded in the synchronization errors instead, a retry would not fix it.
func (h *Handler) ApplyGitHubWebhook(ctx context.Context, event github.WebhookEvent) (err error) {
	if strings.TrimSpace(event.OwnerID) == "" || h.connectors == nil {
		return nil
	}

	connection, ok := h.webhookConnector(ctx, event)
	if !ok {
		return nil
	}

	repository := normalizeGitHubRepository(event.Repository)
	if repository == "" {
		return nil
	}
	// The notification follows the saved projection. The other replicas also
	// receive it through the MongoDB change stream.
	defer func() {
		if err == nil {
			h.notifyGitHubProjection(event.OwnerID)
		}
	}()

	switch event.Event {
	case githubSyncKindIssues:
		return h.applyIssueWebhook(ctx, event.OwnerID, connection, repository, event.Payload)
	case "pull_request":
		return h.applyPullRequestWebhook(ctx, event.OwnerID, connection, repository, event.Payload)
	case "pull_request_review":
		return h.applyPullRequestReviewWebhook(ctx, event.OwnerID, connection, repository, event.Payload)
	case "push":
		return h.applyPushWebhook(ctx, event.OwnerID, connection, repository, event.Payload)
	case "workflow_run":
		return h.applyWorkflowRunWebhook(ctx, connection, repository, event)
	case "workflow_job":
		return h.applyWorkflowJobWebhook(ctx, event)
	case "check_run":
		return h.applyCheckRunWebhook(ctx, event.OwnerID, connection, repository, event)
	default:
		return nil
	}
}

func (h *Handler) notifyGitHubProjection(owner string) {
	if h.liveHub != nil && owner != "" {
		_, _ = h.liveHub.Publish(live.Event{OwnerID: owner, Scope: live.ScopeOwner, Resource: "github"})
	}
}

// webhookConnector returns the first active connector that verified the
// delivery's signature and still authorizes its repository.
func (h *Handler) webhookConnector(ctx context.Context, event github.WebhookEvent) (connector.Connector, bool) {
	for _, connectorID := range event.ConnectorIDs {
		connection, err := h.connectors.Get(ctx, event.OwnerID, connectorID)
		if err != nil || connection.Provider != connector.ProviderGitHub ||
			connection.Status != connector.StatusActive || connection.ArchivedAt != nil ||
			!connection.AllowsRepository(event.Repository) {
			continue
		}

		return connection, true
	}

	return connector.Connector{}, false
}

func (h *Handler) applyIssueWebhook(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	payload []byte,
) error {
	if h.organization == nil || h.githubIssueLinks == nil {
		return nil
	}

	var value struct {
		Action string               `json:"action"`
		Issue  platformgithub.Issue `json:"issue"`
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return fmt.Errorf("decode issues webhook: %w", err)
	}

	// A deleted or transferred Issue keeps its Girdra card: nothing is removed
	// physically, the card stays as last synchronized.
	if value.Issue.Number < 1 || value.Issue.PullRequest != nil ||
		value.Action == "deleted" || value.Action == "transferred" {
		return nil
	}

	mappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		h.saveGitHubSyncError(ctx, connection.ID, repository, message.DetailOf(message.GitHubMappingInvalid.New()))

		return nil
	}

	statusMappings, err := decodeGitHubStatusMappings(connection.Config[githubRepositoryStatusMappingsConfigKey])
	if err != nil {
		h.saveGitHubSyncError(
			ctx,
			connection.ID,
			repository,
			message.DetailOf(message.GitHubStatusMappingInvalid.New()),
		)

		return nil
	}

	statusMapping, hasStatusMapping := statusMappings[repository]

	mappedList, statusMapping, err := h.githubIssueTarget(
		ctx, owner, repository, strings.TrimSpace(mappings[repository]), statusMapping, hasStatusMapping,
	)
	if err != nil {
		h.saveGitHubSyncError(ctx, connection.ID, repository, message.DetailOf(err))

		return nil
	}

	report := githubSyncReport{}
	h.syncGitHubIssue(
		ctx, owner, connection, repository, mappedList, statusMapping, hasStatusMapping, value.Issue, &report,
	)

	return reportFailures(report)
}

func reportFailures(report githubSyncReport) error {
	failures := make([]error, 0, len(report.Errors))
	for _, failure := range report.Errors {
		failures = append(failures, errors.New(failure.Detail.Message))
	}

	return errors.Join(failures...)
}

func (h *Handler) knownGitHubPullRequest(
	ctx context.Context,
	owner, workspace, repository string,
	number int,
) (*github.PullRequest, error) {
	known, err := h.githubPullRequests.List(ctx, owner, workspace, github.PullRequestFilter{Repository: repository})
	if err != nil {
		return nil, message.GitHubProjectionUnreadable.Wrap(err)
	}

	for index := range known {
		if known[index].Number == number {
			return &known[index], nil
		}
	}

	return nil, nil //nolint:nilnil // An unknown Pull Request is not an error.
}

func (h *Handler) pullRequestWebhookWorkspace(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
) (string, error) {
	if h.githubPullRequests == nil || h.organization == nil {
		return "", nil
	}

	mappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return "", nil //nolint:nilerr // An invalid mapping is reported by the synchronization.
	}

	return h.githubPullRequestWorkspace(ctx, owner, connection, mappings, repository)
}

func (h *Handler) applyPullRequestWebhook(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	payload []byte,
) error {
	var value struct {
		Action      string                     `json:"action"`       //nolint:tagliatelle // GitHub external payload.
		PullRequest platformgithub.PullRequest `json:"pull_request"` //nolint:tagliatelle // GitHub external payload.
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return fmt.Errorf("decode pull_request webhook: %w", err)
	}

	if value.PullRequest.Number < 1 {
		return nil
	}

	workspace, err := h.pullRequestWebhookWorkspace(ctx, owner, connection, repository)
	if err != nil || workspace == "" {
		return err
	}

	known, err := h.knownGitHubPullRequest(ctx, owner, workspace, repository, value.PullRequest.Number)
	if err != nil {
		return err
	}

	// GitHub may deliver an older state after a newer one. The authoritative
	// merged-close event still needs its fallback even when sync recorded the
	// merged projection first.
	mergedCloseEvent := value.Action == githubStateClosed && value.PullRequest.Merged

	staleProjection := known != nil && known.UpdatedAt.After(value.PullRequest.UpdatedAt.UTC())
	if staleProjection && !mergedCloseEvent {
		return nil
	}

	projection := githubPullRequestProjection(
		owner, workspace, connection.ID, repository, value.PullRequest, known,
	)
	if staleProjection {
		return h.closeMergedPullRequestItems(
			ctx, owner, connection, repository, projection, true,
		)
	}

	if known == nil || known.HeadSHA != projection.HeadSHA {
		projection.ChecksState = h.localChecksState(ctx, owner, repository, projection.HeadSHA)
	}

	if err := h.githubPullRequests.Upsert(ctx, projection); err != nil {
		return err
	}

	return h.closeMergedPullRequestItems(
		ctx, owner, connection, repository, projection, value.Action == githubStateClosed,
	)
}

// localChecksState aggregates the checks stored for a commit; with none yet,
// the checks are pending.
func (h *Handler) localChecksState(ctx context.Context, owner, repository, headSHA string) string {
	if h.githubActions == nil || strings.TrimSpace(headSHA) == "" {
		return githubPendingState
	}

	checks, err := h.githubActions.ListCheckRuns(ctx, owner, repository, headSHA)
	if err != nil {
		return githubPendingState
	}

	return github.ChecksState(checks)
}

// applyPullRequestReviewWebhook follows the latest review decision. The
// reconciliation re-reads every review and corrects a decision that another
// reviewer's earlier review should outweigh.
func (h *Handler) applyPullRequestReviewWebhook(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	payload []byte,
) error {
	var value struct {
		Action string `json:"action"`
		Review struct {
			State string `json:"state"`
		} `json:"review"`
		PullRequest struct {
			Number int `json:"number"`
		} `json:"pull_request"` //nolint:tagliatelle // GitHub external payload.
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return fmt.Errorf("decode pull_request_review webhook: %w", err)
	}

	state := ""

	switch {
	case value.Action == "dismissed":
		state = githubPendingState
	case value.Action == "submitted" && strings.EqualFold(value.Review.State, "approved"):
		state = "approved"
	case value.Action == "submitted" && strings.EqualFold(value.Review.State, "changes_requested"):
		state = "changes_requested"
	}

	if state == "" || value.PullRequest.Number < 1 {
		return nil
	}

	workspace, err := h.pullRequestWebhookWorkspace(ctx, owner, connection, repository)
	if err != nil || workspace == "" {
		return err
	}

	known, err := h.knownGitHubPullRequest(ctx, owner, workspace, repository, value.PullRequest.Number)
	if err != nil || known == nil || known.ReviewState == state {
		return err
	}

	known.ReviewState = state
	known.SyncedAt = nowUTC()

	return h.githubPullRequests.Upsert(ctx, *known)
}

// applyPushWebhook refreshes the workflow catalog when a workflow file of the
// default branch changed, so the next scheduled run follows the new cron.
func (h *Handler) applyPushWebhook(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	payload []byte,
) error {
	push, ok := github.DecodePushEvent(payload)
	if !ok || !push.OnDefaultBranch() || !push.WorkflowChanged || h.githubActions == nil {
		return nil
	}

	_, token, err := h.githubAccessToken(ctx, owner, connection)
	if err != nil {
		// The 30-minute reconciliation reads the catalog again.
		return nil //nolint:nilerr // An expired authorization is reported by the reconciliation.
	}

	return h.refreshGitHubWorkflows(ctx, owner, token, repository)
}

func (h *Handler) applyWorkflowRunWebhook(
	ctx context.Context,
	connection connector.Connector,
	repository string,
	event github.WebhookEvent,
) error {
	if h.githubActions == nil {
		return nil
	}

	run, ok := github.DecodeActionRun(event.Payload, event.Repository)
	if !ok {
		return nil
	}

	return h.persistGitHubActionRun(ctx, event.OwnerID, connection, repository, run)
}

// persistGitHubActionRun stores a run and dispatches successful completions to
// the same status-transition rules regardless of whether the run came from a
// webhook or an Actions synchronization. Read the monotonic persisted value
// back before dispatching so an older delivery cannot override a newer attempt.
func (h *Handler) persistGitHubActionRun(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	run github.ActionRun,
) error {
	if h.githubActions == nil {
		return nil
	}

	if err := h.githubActions.SaveRun(ctx, owner, run); err != nil {
		return err
	}

	if !strings.EqualFold(run.Status, "completed") ||
		!strings.EqualFold(run.Conclusion, "success") ||
		run.WorkflowID < 1 || strings.TrimSpace(run.HeadSHA) == "" {
		return nil
	}

	currentRuns, err := h.githubActions.ListRuns(
		ctx, owner, repository, run.WorkflowID, githubWorkflowTransitionRunsLimit,
	)
	if err != nil {
		return message.GitHubRunNotSaved.Wrap(err)
	}

	persisted := false

	for _, current := range currentRuns {
		if current.ID == run.ID {
			run = current
			persisted = true

			break
		}
	}

	if !persisted {
		return fmt.Errorf("GitHub run %d is missing after it was saved", run.ID)
	}

	return h.applySuccessfulWorkflowStatusRules(ctx, owner, connection, repository, run)
}

func (h *Handler) applyWorkflowJobWebhook(ctx context.Context, event github.WebhookEvent) error {
	if h.githubActions == nil {
		return nil
	}

	job, ok := github.DecodeActionJob(event.Payload, event.Repository)
	if !ok {
		return nil
	}

	return h.githubActions.SaveJob(ctx, event.OwnerID, job)
}

// applyCheckRunWebhook stores the check then projects the checks state of the
// Pull Requests whose head is the checked commit.
func (h *Handler) applyCheckRunWebhook(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository string,
	event github.WebhookEvent,
) error {
	if h.githubActions == nil {
		return nil
	}

	check, ok := github.DecodeCheckRun(event.Payload, event.Repository)
	if !ok {
		return nil
	}

	if err := h.githubActions.SaveCheckRun(ctx, owner, check); err != nil {
		return err
	}

	workspace, err := h.pullRequestWebhookWorkspace(ctx, owner, connection, repository)
	if err != nil || workspace == "" {
		return err
	}

	pulls, err := h.githubPullRequests.List(ctx, owner, workspace, github.PullRequestFilter{Repository: repository})
	if err != nil {
		return message.GitHubProjectionUnreadable.Wrap(err)
	}

	state := ""

	for _, pull := range pulls {
		if pull.HeadSHA != check.HeadSHA {
			continue
		}

		if state == "" {
			state = h.localChecksState(ctx, owner, repository, check.HeadSHA)
		}

		if pull.ChecksState == state {
			continue
		}

		pull.ChecksState, pull.SyncedAt = state, nowUTC()
		if err := h.githubPullRequests.Upsert(ctx, pull); err != nil {
			return err
		}
	}

	return nil
}

func (h *Handler) saveGitHubCheckRuns(
	ctx context.Context,
	owner, repository string,
	checks []platformgithub.CheckRun,
) {
	if h.githubActions == nil {
		return
	}

	for _, value := range checks {
		if value.ID < 1 || value.HeadSHA == "" {
			continue
		}

		_ = h.githubActions.SaveCheckRun(ctx, owner, github.CheckRun{
			ID: value.ID, Repository: repository, HeadSHA: value.HeadSHA, Name: value.Name,
			Status: value.Status, Conclusion: value.Conclusion, URL: value.HTMLURL,
			StartedAt: utcOrZero(value.StartedAt), CompletedAt: utcOrZero(value.CompletedAt),
		})
	}
}

func utcOrZero(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}

	return value.UTC()
}

// refreshGitHubWorkflows stores the workflows of a repository with the cron
// of their `schedule` trigger. A file that cannot be read (no
// `contents: read`) is marked unknown and the next run is then estimated.
func (h *Handler) refreshGitHubWorkflows(ctx context.Context, owner, token, repository string) error {
	ownerName, name, _ := strings.Cut(repository, "/")
	client := h.githubAPIClient()

	values, err := client.ListWorkflows(ctx, token, ownerName, name)
	if err != nil {
		return githubCallFailure(message.GitHubWorkflowsUnreadable, err)
	}

	catalog := github.ActionWorkflows{Repository: repository, SyncedAt: nowUTC()}
	inspections := 0

	for _, value := range values {
		workflow := github.ActionWorkflow{
			ID: value.ID, Name: value.Name, Path: value.Path, State: value.State, URL: value.HTMLURL,
		}

		if value.State == githubWorkflowActiveState && value.Path != "" && inspections < githubActionsWorkflowFiles {
			inspections++

			if content, fileErr := client.GetFileContent(ctx, token, ownerName, name, value.Path); fileErr == nil {
				workflow.Schedules, workflow.SchedulesKnown = github.WorkflowCronSchedules(content), true
			}
		}

		catalog.Workflows = append(catalog.Workflows, workflow)
	}

	return h.githubActions.SaveWorkflows(ctx, owner, catalog)
}

// refreshGitHubActions rebuilds the Actions read model of a repository from
// the API: workflows, recent runs and the jobs of the runs still in progress.
// It catches up any workflow_run or workflow_job delivery that was missed.
func (h *Handler) refreshGitHubActions(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	token, repository string,
) (int, error) {
	if h.githubActions == nil {
		return 0, nil
	}

	if err := h.refreshGitHubWorkflows(ctx, owner, token, repository); err != nil {
		return 0, err
	}

	ownerName, name, _ := strings.Cut(repository, "/")
	client := h.githubAPIClient()

	apiRuns, err := client.ListWorkflowRuns(ctx, token, ownerName, name, 0, "", githubActionsRunsPage)
	if err != nil {
		return 0, githubCallFailure(message.GitHubRunsUnreadable, err)
	}

	runs := actionRunsFromAPI(repository, apiRuns)

	// The newest runs of the repository may all come from one busy workflow:
	// the last runs of each workflow keep a pinned workflow up to date.
	catalog, err := h.githubActions.GetWorkflows(ctx, owner, repository)
	if err != nil {
		return 0, err
	}

	for index, workflow := range catalog.Workflows {
		if index == githubActionsWorkflowFiles {
			break
		}

		values, listErr := client.ListWorkflowRuns(
			ctx,
			token,
			ownerName,
			name,
			workflow.ID,
			"",
			githubActionsWorkflowRunsPage,
		)
		if listErr != nil {
			// The repository runs were read with the same permission: a
			// workflow failing alone keeps the runs already read.
			continue
		}

		runs = append(runs, actionRunsFromAPI(repository, values)...)
	}

	saved := 0
	seen := make(map[int64]bool, len(runs))

	for _, run := range runs {
		if seen[run.ID] {
			continue
		}

		seen[run.ID] = true

		if err := h.persistGitHubActionRun(ctx, owner, connection, repository, run); err != nil {
			return saved, message.GitHubRunNotSaved.Wrap(err)
		}

		saved++

		if github.IsRunFinished(run) {
			continue
		}

		if err := h.refreshGitHubRunJobs(ctx, owner, token, repository, run.ID); err != nil {
			return saved, err
		}
	}

	return saved, nil
}

func (h *Handler) refreshGitHubRunJobs(ctx context.Context, owner, token, repository string, runID int64) error {
	ownerName, name, _ := strings.Cut(repository, "/")

	jobs, err := h.githubAPIClient().ListRunJobs(ctx, token, ownerName, name, runID)
	if err != nil {
		return githubCallFailure(message.GitHubJobsUnreadable, err)
	}

	for _, value := range jobs {
		if value.ID < 1 {
			continue
		}

		job := github.ActionJob{
			ID: value.ID, RunID: runID, RunAttempt: max(value.RunAttempt, 1), Repository: repository,
			Name: value.Name, Status: value.Status, Conclusion: value.Conclusion, URL: value.HTMLURL,
			StartedAt: utcOrZero(value.StartedAt), CompletedAt: utcOrZero(value.CompletedAt),
		}
		for _, step := range value.Steps {
			job.Steps = append(job.Steps, github.RunStep{Name: step.Name, Status: step.Status})
		}

		if err := h.githubActions.SaveJob(ctx, owner, job); err != nil {
			return message.GitHubJobNotSaved.Wrap(err)
		}
	}

	return nil
}

// runGitHubActionsSync refreshes the Actions of the repositories mapped to a
// list, the only places where they are shown.
func (h *Handler) runGitHubActionsSync(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	token, requested string,
	report *githubSyncReport,
) {
	if h.githubActions == nil {
		return
	}

	mappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return
	}

	for repository, listID := range mappings {
		if strings.TrimSpace(listID) == "" || !connection.AllowsRepository(repository) ||
			(requested != "" && repository != requested) {
			continue
		}

		if ctx.Err() != nil {
			return
		}

		saved, err := h.refreshGitHubActions(ctx, owner, connection, token, repository)
		report.ActionRuns += saved

		if err != nil {
			report.fail(repository, err)
		}
	}
}
