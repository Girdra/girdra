package api

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

const (
	// githubOverviewStoredRuns bounds the local runs read per display.
	githubOverviewStoredRuns     = 100
	githubOverviewSourceLocal    = "local"
	githubOverviewSourceWebhooks = "webhooks"
	githubJobRefreshInterval     = 20 * time.Second
)

type githubActionsOverviewQuery struct {
	ID         string `path:"id"`
	Repository string `          query:"repository" required:"true"`
	ListID     string `          query:"listId"     required:"true"`
	WorkflowID int64  `          query:"workflowId" required:"false" minimum:"0"`
}

type githubWorkflowDTO struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	State string `json:"state,omitempty"`
	URL   string `json:"url,omitempty"`
}

type githubRunProgressDTO struct {
	CompletedJobs  int    `json:"completedJobs"`
	TotalJobs      int    `json:"totalJobs"`
	CompletedSteps int    `json:"completedSteps"`
	TotalSteps     int    `json:"totalSteps"`
	CurrentJob     string `json:"currentJob,omitempty"`
	CurrentStep    string `json:"currentStep,omitempty"`
}

type githubNextRunDTO struct {
	At           string `json:"at"`
	Cron         string `json:"cron,omitempty"`
	WorkflowID   int64  `json:"workflowId,omitempty"`
	WorkflowName string `json:"workflowName,omitempty"`
	Estimated    bool   `json:"estimated"`
}

type githubActionsOverviewDTO struct {
	Repository    string                `json:"repository"`
	Source        string                `json:"source"                  enum:"local,webhooks"`
	SyncedAt      string                `json:"syncedAt,omitempty"`
	WorkflowID    int64                 `json:"workflowId,omitempty"`
	Workflows     []githubWorkflowDTO   `json:"workflows"`
	Current       *githubActionRunDTO   `json:"current,omitempty"`
	Progress      *githubRunProgressDTO `json:"progress,omitempty"`
	Latest        *githubActionRunDTO   `json:"latest,omitempty"`
	Next          *githubNextRunDTO     `json:"next,omitempty"`
	Warning       string                `json:"warning,omitempty"`
	WarningDetail *message.Detail       `json:"warningDetail,omitempty"`
}

func (o *githubActionsOverviewDTO) setWarning(code message.Code) {
	o.Warning, o.WarningDetail = code.Text(), &message.Detail{Code: code.ID(), Message: code.Text()}
}

type githubActionsOverviewOutput struct {
	Body githubActionsOverviewDTO
}

func registerGitHubActionsOverview(api huma.API, h *Handler) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/{id}/github/actions/overview",
		"get-github-actions-overview",
		h.getGitHubActionsOverview,
	)
}

// githubActionsTarget checks that the repository is allowed by the connector
// and mapped to the list, the only places where its Actions are shown.
func (h *Handler) githubActionsTarget(
	ctx context.Context,
	connectorID, rawRepository, rawListID string,
) (string, connector.Connector, string, error) {
	// The Actions are read locally: an expired GitHub authorization must not
	// hide them, so the token is not required here.
	owner, connection, err := h.githubConnector(ctx, connectorID)
	if err != nil {
		return "", connector.Connector{}, "", err
	}

	repositoryName := normalizeGitHubRepository(rawRepository)
	if repositoryName == "" || !connection.AllowsRepository(repositoryName) {
		return "", connector.Connector{}, "", httpproblem.New(
			http.StatusUnprocessableEntity,
			message.GitHubRepositoryRefused,
		)
	}

	mappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return "", connector.Connector{}, "", httpproblem.New(
			http.StatusUnprocessableEntity,
			message.GitHubMappingInvalid,
		)
	}

	listID := strings.TrimSpace(rawListID)
	if listID == "" || mappings[repositoryName] != listID {
		return "", connector.Connector{}, "", httpproblem.New(
			http.StatusUnprocessableEntity,
			message.GitHubRepositoryNotLinked,
		)
	}

	if err := h.validateGitHubMappingList(ctx, owner, connection, listID); err != nil {
		return "", connector.Connector{}, "", err
	}

	return owner, connection, repositoryName, nil
}

// webhookActionRuns projects the workflow_run deliveries of one repository,
// newest first, keeping only the deliveries of this owner.
func (h *Handler) webhookActionRuns(
	ctx context.Context,
	owner, connectorID, repositoryName string,
) ([]github.ActionRun, error) {
	repository, ok := h.githubEvents.(github.ProcessingEventRepository)
	if !ok {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.GitHubLogUnavailable)
	}

	var (
		values []github.WebhookEvent
		err    error
	)

	if recent, ok := h.githubEvents.(github.RecentWebhookEventRepository); ok {
		values, err = recent.ListRecent(ctx, connectorID, "workflow_run", repositoryName, 1000)
	} else {
		values, err = repository.List(ctx, connectorID, "")
	}

	if err != nil {
		return nil, problem(err)
	}

	ownedEvents := make([]github.WebhookEvent, 0, len(values))
	for _, value := range values {
		if value.OwnerID == "" || value.OwnerID == owner {
			ownedEvents = append(ownedEvents, value)
		}
	}

	return github.ActionRunsFromWebhooks(ownedEvents, []string{repositoryName}), nil
}

func (h *Handler) getGitHubActionsOverview(
	ctx context.Context,
	in *githubActionsOverviewQuery,
) (*githubActionsOverviewOutput, error) {
	owner, connection, repositoryName, err := h.githubActionsTarget(ctx, in.ID, in.Repository, in.ListID)
	if err != nil {
		return nil, err
	}

	if h.githubActions == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.GitHubRunsUnavailable)
	}

	catalog, err := h.githubActions.GetWorkflows(ctx, owner, repositoryName)
	if err != nil {
		return nil, problem(err)
	}

	// First display of a repository: read GitHub once, webhooks and the
	// reconciliation keep the local runs current afterwards.
	if catalog.SyncedAt.IsZero() && h.refreshGitHubActionsNow(ctx, owner, connection, repositoryName) {
		if catalog, err = h.githubActions.GetWorkflows(ctx, owner, repositoryName); err != nil {
			return nil, problem(err)
		}
	}

	runs, err := h.githubActions.ListRuns(ctx, owner, repositoryName, in.WorkflowID, githubOverviewStoredRuns)
	if err != nil {
		return nil, problem(err)
	}

	if catalog.SyncedAt.IsZero() && len(runs) == 0 {
		return h.webhookActionsOverview(ctx, owner, in, repositoryName)
	}

	result := githubActionsOverviewDTO{
		Repository: repositoryName, WorkflowID: in.WorkflowID, Source: githubOverviewSourceLocal,
		Workflows: mergeWorkflows(catalog.Workflows, runs), SyncedAt: githubTimeString(catalog.SyncedAt),
	}
	if catalog.SyncedAt.IsZero() {
		result.setWarning(message.GitHubWorkflowsPending)
	}

	current, latest := github.SelectRuns(runsNewestFirst(runs), in.WorkflowID)
	result.Current, result.Latest = actionRunDTOPointer(current), actionRunDTOPointer(latest)

	if current == nil {
		result.Next = nextRunDTO(
			github.NextRunFromWorkflows(catalog.Workflows, runsNewestFirst(runs), in.WorkflowID, nowUTC()),
		)

		return &githubActionsOverviewOutput{Body: result}, nil
	}

	jobs, err := h.githubActions.ListJobs(ctx, owner, current.ID)
	if err != nil {
		return nil, problem(err)
	}

	if runJobs := github.RunJobs(jobs); len(runJobs) > 0 {
		progress := github.MeasureProgress(runJobs)
		result.Progress = &githubRunProgressDTO{
			CompletedJobs: progress.CompletedJobs, TotalJobs: progress.TotalJobs,
			CompletedSteps: progress.CompletedSteps, TotalSteps: progress.TotalSteps,
			CurrentJob: progress.CurrentJob, CurrentStep: progress.CurrentStep,
		}
	}

	h.refreshRunningJobsLater(ctx, owner, connection, repositoryName, current.ID)

	return &githubActionsOverviewOutput{Body: result}, nil
}

// refreshGitHubActionsNow reads the Actions of a repository from GitHub and
// reports whether the local store was refreshed.
func (h *Handler) refreshGitHubActionsNow(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repositoryName string,
) bool {
	_, token, err := h.githubAccessToken(ctx, owner, connection)
	if err != nil {
		return false
	}

	_, err = h.refreshGitHubActions(ctx, owner, connection, token, repositoryName)

	return err == nil
}

// webhookActionsOverview projects the webhook inbox when the repository was
// never read from GitHub (authorization expired before the first display).
func (h *Handler) webhookActionsOverview(
	ctx context.Context,
	owner string,
	in *githubActionsOverviewQuery,
	repositoryName string,
) (*githubActionsOverviewOutput, error) {
	runs, err := h.webhookActionRuns(ctx, owner, in.ID, repositoryName)
	if err != nil {
		return nil, err
	}

	result := githubActionsOverviewDTO{
		Repository: repositoryName, WorkflowID: in.WorkflowID, Source: githubOverviewSourceWebhooks,
		Workflows: workflowsFromRuns(runs),
	}
	result.setWarning(message.GitHubUnreachable)

	current, latest := github.SelectRuns(runsNewestFirst(runs), in.WorkflowID)
	result.Current, result.Latest = actionRunDTOPointer(current), actionRunDTOPointer(latest)

	if current == nil {
		result.Next = nextRunDTO(github.EstimateNextScheduledRun(runsNewestFirst(runs), in.WorkflowID, nowUTC()))
	}

	return &githubActionsOverviewOutput{Body: result}, nil
}

// refreshRunningJobsLater re-reads, in the background and at most every
// githubJobRefreshInterval, the steps of the run in progress: GitHub sends a
// workflow_job delivery when a job starts or ends, not at each step. The
// stored jobs then notify the open lists through the live stream.
func (h *Handler) refreshRunningJobsLater(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repositoryName string,
	runID int64,
) {
	now := nowUTC()

	h.githubJobRefreshMu.Lock()
	if h.githubJobRefreshes == nil {
		h.githubJobRefreshes = map[int64]time.Time{}
	}

	for id, at := range h.githubJobRefreshes {
		if now.Sub(at) > time.Hour {
			delete(h.githubJobRefreshes, id)
		}
	}

	if last, ok := h.githubJobRefreshes[runID]; ok && now.Sub(last) < githubJobRefreshInterval {
		h.githubJobRefreshMu.Unlock()

		return
	}

	h.githubJobRefreshes[runID] = now
	h.githubJobRefreshMu.Unlock()

	background, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)

	go func() {
		defer cancel()

		if _, token, err := h.githubAccessToken(background, owner, connection); err == nil {
			_ = h.refreshGitHubRunJobs(background, owner, token, repositoryName, runID)
		}
	}()
}

// mergeWorkflows lists the stored workflows, plus the ones only known from a
// run (a workflow added since the last catalog read).
func mergeWorkflows(workflows []github.ActionWorkflow, runs []github.ActionRun) []githubWorkflowDTO {
	result := make([]githubWorkflowDTO, 0, len(workflows))
	seen := make(map[int64]bool, len(workflows))

	for _, workflow := range workflows {
		seen[workflow.ID] = true
		result = append(result, githubWorkflowDTO{
			ID: workflow.ID, Name: workflow.Name, Path: workflow.Path, State: workflow.State, URL: workflow.URL,
		})
	}

	for _, workflow := range workflowsFromRuns(runs) {
		if !seen[workflow.ID] {
			result = append(result, workflow)
		}
	}

	return result
}

func actionRunsFromAPI(repositoryName string, values []platformgithub.WorkflowRun) []github.ActionRun {
	runs := make([]github.ActionRun, 0, len(values))
	for _, value := range values {
		run := github.ActionRun{
			ID: value.ID, WorkflowID: value.WorkflowID, Repository: repositoryName, Name: value.Name,
			RunNumber: value.RunNumber, Attempt: value.RunAttempt, Event: value.Event,
			Branch: value.HeadBranch, Status: value.Status, Conclusion: value.Conclusion,
			URL: value.HTMLURL, Actor: value.Actor.Login, HeadSHA: value.HeadSHA,
			CreatedAt: value.CreatedAt.UTC(), UpdatedAt: value.UpdatedAt.UTC(),
		}
		if value.RunStartedAt != nil {
			run.StartedAt = value.RunStartedAt.UTC()
		}

		runs = append(runs, run)
	}

	return runs
}

// runsNewestFirst orders runs by creation: the webhook projection is ordered
// by last update, where an old run re-run would come first.
func runsNewestFirst(runs []github.ActionRun) []github.ActionRun {
	sorted := slices.Clone(runs)
	slices.SortStableFunc(sorted, func(left, right github.ActionRun) int {
		return right.CreatedAt.Compare(left.CreatedAt)
	})

	return sorted
}

func workflowsFromRuns(runs []github.ActionRun) []githubWorkflowDTO {
	seen := make(map[int64]bool)
	result := make([]githubWorkflowDTO, 0)

	for _, run := range runs {
		if run.WorkflowID < 1 || seen[run.WorkflowID] {
			continue
		}

		seen[run.WorkflowID] = true
		result = append(result, githubWorkflowDTO{ID: run.WorkflowID, Name: run.Name})
	}

	slices.SortFunc(result, func(left, right githubWorkflowDTO) int {
		return strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
	})

	return result
}

func actionRunDTO(run github.ActionRun) githubActionRunDTO {
	return githubActionRunDTO{
		ID: run.ID, WorkflowID: run.WorkflowID, Repository: run.Repository, Name: run.Name,
		RunNumber: run.RunNumber, Attempt: run.Attempt, Event: run.Event, Branch: run.Branch,
		Status: run.Status, Conclusion: run.Conclusion, URL: run.URL, Actor: run.Actor,
		CreatedAt: githubTimeString(run.CreatedAt), UpdatedAt: githubTimeString(run.UpdatedAt),
		StartedAt: githubTimeString(run.StartedAt), HeadSHA: run.HeadSHA,
	}
}

func actionRunDTOPointer(run *github.ActionRun) *githubActionRunDTO {
	if run == nil {
		return nil
	}

	value := actionRunDTO(*run)

	return &value
}

func nextRunDTO(value *github.NextScheduledRun) *githubNextRunDTO {
	if value == nil {
		return nil
	}

	return &githubNextRunDTO{
		At: value.At.UTC().Format(time.RFC3339), Cron: value.Cron, WorkflowID: value.WorkflowID,
		WorkflowName: value.WorkflowName, Estimated: value.Estimated,
	}
}
