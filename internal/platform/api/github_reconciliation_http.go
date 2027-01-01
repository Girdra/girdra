package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

type githubReconciliationInput struct {
	ID   string `path:"id"`
	Body struct {
		Repository string `json:"repository" required:"false"`
	}
}

// githubReconciliationOutput keeps the historical counters, filled once the
// background run has finished, and adds the status of that run.
type githubReconciliationOutput struct {
	Body githubSyncRunDTO
}

type githubWebhookEventQuery struct {
	ID     string `path:"id"`
	Status string `          query:"status" required:"false"`
}

type githubWebhookEventDTO struct {
	DeliveryID      string          `json:"deliveryId"`
	Event           string          `json:"event"`
	Repository      string          `json:"repository"`
	Status          string          `json:"status"`
	Attempts        int             `json:"attempts"`
	LastError       string          `json:"lastError,omitempty"`
	LastErrorDetail *message.Detail `json:"lastErrorDetail,omitempty"`
	ReceivedAt      string          `json:"receivedAt"`
	ProcessedAt     string          `json:"processedAt,omitempty"`
}

type githubWebhookEventsOutput struct {
	Body []githubWebhookEventDTO
}

type githubActionsQuery struct {
	ID         string `path:"id"`
	Repository string `          query:"repository" required:"true"`
	ListID     string `          query:"listId"     required:"true"`
}

type githubActionRunDTO struct {
	ID         int64  `json:"id"`
	WorkflowID int64  `json:"workflowId,omitempty"`
	Repository string `json:"repository"`
	Name       string `json:"name"`
	RunNumber  int    `json:"runNumber"`
	Attempt    int    `json:"attempt"`
	Event      string `json:"event"`
	Branch     string `json:"branch"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	URL        string `json:"url"`
	Actor      string `json:"actor"`
	CreatedAt  string `json:"createdAt,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
	StartedAt  string `json:"startedAt,omitempty"`
	HeadSHA    string `json:"headSha"`
}

type githubActionsOutput struct {
	Body []githubActionRunDTO
}

type githubSyncErrorDTO struct {
	ID         string `json:"id"`
	Repository string `json:"repository,omitempty"`
	message.Detail
	OccurredAt string `json:"occurredAt"`
}

type githubSyncErrorsQuery struct {
	ID string `path:"id"`
}

type githubSyncErrorsOutput struct {
	Body []githubSyncErrorDTO
}

func registerGitHubReconciliation(api huma.API, h *Handler) {
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/{id}/github/reconcile",
		"reconcile-github",
		h.reconcileGitHub,
	)
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/{id}/github/webhook-events",
		"list-github-webhook-events",
		h.listGitHubWebhookEvents,
	)
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/{id}/github/actions",
		"list-github-actions-from-webhooks",
		h.listGitHubActions,
	)
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/{id}/github/sync-errors",
		"list-github-sync-errors",
		h.listGitHubSyncErrors,
	)
}

func (h *Handler) listGitHubActions(
	ctx context.Context,
	in *githubActionsQuery,
) (*githubActionsOutput, error) {
	owner, connection, repositoryName, err := h.githubActionsTarget(ctx, in.ID, in.Repository, in.ListID)
	if err != nil {
		return nil, err
	}

	runs, err := h.webhookActionRuns(ctx, owner, in.ID, repositoryName)
	if err != nil {
		return nil, err
	}

	result := make([]githubActionRunDTO, 0, len(runs))
	for _, run := range runs {
		if connection.AllowsRepository(run.Repository) {
			result = append(result, actionRunDTO(run))
		}
	}

	return &githubActionsOutput{Body: result}, nil
}

func githubTimeString(value time.Time) string {
	if value.IsZero() {
		return ""
	}

	return value.UTC().Format(time.RFC3339)
}

// reconcileGitHub starts the Issues then Pull Requests synchronization in the
// background and returns the run; the interface polls sync-status.
func (h *Handler) reconcileGitHub(
	ctx context.Context,
	in *githubReconciliationInput,
) (*githubReconciliationOutput, error) {
	owner, connection, token, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	if h.githubPullRequests == nil || h.organization == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.GitHubSyncUnavailable)
	}

	repository := normalizeGitHubRepository(in.Body.Repository)
	if strings.TrimSpace(in.Body.Repository) != "" {
		if _, ok := allowedGitHubRepositories(connection)[repository]; !ok {
			return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryRefused)
		}
	}

	run := h.startGitHubSync(
		ctx, connection.ID, githubSyncKindReconcile, repository,
		func(background context.Context) (githubSyncReport, error) {
			return h.runGitHubReconciliation(background, owner, connection, token, repository)
		},
	)

	return &githubReconciliationOutput{Body: githubSyncRunView(run)}, nil
}

// runGitHubReconciliation synchronizes the Issues of the mapped repositories,
// then the Pull Requests. A failure on the Issues never prevents the Pull
// Requests from being projected.
func (h *Handler) runGitHubReconciliation(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	token, repository string,
) (githubSyncReport, error) {
	// Even a partial synchronization may have saved projections.
	defer h.notifyGitHubProjection(owner)

	report := githubSyncReport{}

	if h.githubIssueLinks != nil {
		repositories, mappings, statusMappings, err := h.githubIssueSyncPlan(connection, repository)
		if err == nil {
			h.runGitHubIssueSync(ctx, owner, connection, token, repositories, mappings, statusMappings, &report)
		} else {
			report.fail(repository, err)
		}
	}

	err := h.runGitHubPullRequestSync(ctx, owner, connection, token, repository, &report)

	// Actions last: a missed workflow_run or workflow_job delivery is caught
	// up here, the lists then read the local runs.
	h.runGitHubActionsSync(ctx, owner, connection, token, repository, &report)

	return report, err
}

// codedDetail completes an English text of the API with its code, when it has one.
func codedDetail(value message.Detail) *message.Detail {
	if value.Code == "" {
		return nil
	}

	return &value
}

func (h *Handler) saveGitHubSyncError(
	ctx context.Context,
	connectorID, repository string,
	detail message.Detail,
) {
	if h.githubSyncErrors == nil {
		return
	}

	owner, err := h.currentUserID()
	if err != nil {
		return
	}

	_ = h.githubSyncErrors.Save(ctx, github.NewSyncError(
		owner, connectorID, repository, detail, nowUTC(),
	))
}

// ReconcileGitHub is used by the background scheduler with the same service
// path as the manual endpoint. The configured Girdra user is the only runtime
// owner in this deployment, so no owner can be supplied by the job payload.
// Each connector is reconciled even when another one fails.
func (h *Handler) ReconcileGitHub(ctx context.Context) error {
	owner, err := h.currentUserID()
	if err != nil {
		return err
	}

	connectors, err := h.connectors.List(ctx, owner, "", false)
	if err != nil {
		return err
	}

	var failures []error

	for _, connection := range connectors {
		if connection.Provider != connector.ProviderGitHub || connection.Status != connector.StatusActive ||
			connection.ArchivedAt != nil {
			continue
		}

		if _, started := h.githubRuns.begin(connection.ID, githubSyncKindReconcile, "", nowUTC()); !started {
			continue
		}

		connection, token, tokenErr := h.githubAccessToken(ctx, owner, connection)

		report, runErr := githubSyncReport{}, tokenErr
		if tokenErr == nil {
			report, runErr = h.runGitHubReconciliation(ctx, owner, connection, token, "")
		}

		if runErr != nil {
			report.fail("", runErr)
			failures = append(failures, runErr)
		}

		for _, failure := range report.Errors {
			h.saveGitHubSyncError(ctx, connection.ID, failure.Repository, failure.Detail)
		}

		h.githubRuns.finish(connection.ID, report, runErr != nil, nowUTC())
	}

	return errors.Join(failures...)
}

func (h *Handler) listGitHubWebhookEvents(
	ctx context.Context,
	in *githubWebhookEventQuery,
) (*githubWebhookEventsOutput, error) {
	repository, ok := h.githubEvents.(github.ProcessingEventRepository)
	if !ok {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.GitHubLogUnavailable)
	}

	owner, _, _, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	values, err := repository.List(ctx, in.ID, in.Status)
	if err != nil {
		return nil, problem(err)
	}

	result := make([]githubWebhookEventDTO, 0, len(values))
	for _, value := range values {
		if value.OwnerID != "" && value.OwnerID != owner {
			continue
		}

		result = append(result, githubWebhookEventDTO{
			DeliveryID: value.DeliveryID, Event: value.Event, Repository: value.Repository,
			Status: string(value.Status), Attempts: value.Attempts, LastError: value.LastError.Message,
			LastErrorDetail: codedDetail(value.LastError),
			ReceivedAt:      value.ReceivedAt.UTC().Format(time.RFC3339),
			ProcessedAt:     githubTime(value.ProcessedAt),
		})
	}

	return &githubWebhookEventsOutput{Body: result}, nil
}

func (h *Handler) listGitHubSyncErrors(
	ctx context.Context,
	in *githubSyncErrorsQuery,
) (*githubSyncErrorsOutput, error) {
	if h.githubSyncErrors == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.GitHubLogUnavailable)
	}

	owner, _, _, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	values, err := h.githubSyncErrors.List(ctx, owner, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	result := make([]githubSyncErrorDTO, 0, len(values))
	for _, value := range values {
		result = append(result, githubSyncErrorDTO{
			ID: value.ID, Repository: value.Repository, Detail: value.Detail,
			OccurredAt: value.OccurredAt.UTC().Format(time.RFC3339),
		})
	}

	return &githubSyncErrorsOutput{Body: result}, nil
}
