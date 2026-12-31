package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"girdra.dev/girdra/internal/connector"
	"girdra.dev/girdra/internal/github"
	platformgithub "girdra.dev/girdra/internal/platform/github"
	"github.com/danielgtaylor/huma/v2"
)

type githubPullRequestDTO struct {
	ID           string                      `json:"id"`
	WorkspaceID  string                      `json:"workspaceId"`
	ConnectorID  string                      `json:"connectorId"`
	Repository   string                      `json:"repository"`
	Number       int                         `json:"number"`
	NodeID       string                      `json:"nodeId"`
	Title        string                      `json:"title"`
	Body         string                      `json:"body"`
	URL          string                      `json:"url"`
	State        string                      `json:"state"`
	Draft        bool                        `json:"draft"`
	Merged       bool                        `json:"merged"`
	Author       string                      `json:"author"`
	BaseRef      string                      `json:"baseRef"`
	HeadRef      string                      `json:"headRef"`
	ReviewState  string                      `json:"reviewState"`
	ChecksState  string                      `json:"checksState"`
	CreatedAt    string                      `json:"createdAt"`
	UpdatedAt    string                      `json:"updatedAt"`
	ClosedAt     string                      `json:"closedAt,omitempty"`
	MergedAt     string                      `json:"mergedAt,omitempty"`
	IssueLinkIDs []string                    `json:"issueLinkIds"`
	IssueLinks   []githubIssueLinkSummaryDTO `json:"issueLinks"`
}

type githubIssueLinkSummaryDTO struct {
	ID              string   `json:"id"`
	ItemID          string   `json:"itemId"`
	ListID          string   `json:"listId,omitempty"`
	IssueNumber     int      `json:"issueNumber"`
	Title           string   `json:"title"`
	URL             string   `json:"url"`
	State           string   `json:"state"`
	StateReason     string   `json:"stateReason,omitempty"`
	SourceCreatedAt string   `json:"sourceCreatedAt,omitempty"`
	SourceUpdatedAt string   `json:"sourceUpdatedAt,omitempty"`
	SourceClosedAt  string   `json:"sourceClosedAt,omitempty"`
	Author          string   `json:"author,omitempty"`
	Assignees       []string `json:"assignees,omitempty"`
	Labels          []string `json:"labels,omitempty"`
	Milestone       string   `json:"milestone,omitempty"`
}

func githubPullRequestView(
	value github.PullRequest,
	links []githubIssueLinkSummaryDTO,
) githubPullRequestDTO {
	issueIDs := make([]string, 0, len(links))
	for _, link := range links {
		issueIDs = append(issueIDs, link.ID)
	}

	return githubPullRequestDTO{
		ID: value.ID, WorkspaceID: value.WorkspaceID, ConnectorID: value.ConnectorID,
		Repository: value.Repository, Number: value.Number, NodeID: value.NodeID,
		Title: value.Title, Body: value.Body, URL: value.URL, State: value.State,
		Draft: value.Draft, Merged: value.Merged, Author: value.Author,
		BaseRef: value.BaseRef, HeadRef: value.HeadRef, ReviewState: value.ReviewState,
		ChecksState: value.ChecksState, CreatedAt: value.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: value.UpdatedAt.UTC().Format(time.RFC3339),
		ClosedAt:  githubTime(value.ClosedAt), MergedAt: githubTime(value.MergedAt),
		IssueLinkIDs: issueIDs,
		IssueLinks:   links,
	}
}

func githubTime(value *time.Time) string {
	if value == nil {
		return ""
	}

	return value.UTC().Format(time.RFC3339)
}

type githubPullRequestsQuery struct {
	Workspace  string `query:"workspaceId"`
	Repository string `query:"repository"  required:"false"`
	State      string `query:"state"       required:"false"`
	Author     string `query:"author"      required:"false"`
	Review     string `query:"review"      required:"false"`
	Checks     string `query:"checks"      required:"false"`
}

type githubPullRequestsOutput struct {
	Body []githubPullRequestDTO
}

type githubPullRequestSyncInput struct {
	ID   string `path:"id"`
	Body struct {
		Repository string `json:"repository" required:"false"`
	}
}

type githubPullRequestSyncOutput struct {
	Body struct {
		Synced  int `json:"synced"`
		Skipped int `json:"skipped"`
	}
}

func registerGitHubPullRequestProjection(api huma.API, h *Handler) {
	reg(api, http.MethodGet, "/api/v1/github/pull-requests", "list-github-pull-requests", h.listGitHubPullRequests)
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/{id}/github/sync-pull-requests",
		"sync-github-pull-requests",
		h.syncGitHubPullRequests,
	)
}

func (h *Handler) listGitHubPullRequests(
	ctx context.Context,
	in *githubPullRequestsQuery,
) (*githubPullRequestsOutput, error) {
	if h.githubPullRequests == nil {
		return nil, huma.NewError(http.StatusServiceUnavailable, "Projection GitHub indisponible.")
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	values, err := h.githubPullRequests.List(ctx, owner, in.Workspace, github.PullRequestFilter{
		Repository: in.Repository, State: in.State, Author: in.Author,
		ReviewState: in.Review, ChecksState: in.Checks,
	})
	if err != nil {
		return nil, problem(err)
	}

	result := make([]githubPullRequestDTO, 0, len(values))
	for _, value := range values {
		links, linkErr := h.githubPullRequestLinkSummaries(
			ctx, owner, in.Workspace, value.Repository, value.Number,
		)
		if linkErr != nil {
			return nil, linkErr
		}

		result = append(result, githubPullRequestView(value, links))
	}

	return &githubPullRequestsOutput{Body: result}, nil
}

func (h *Handler) githubPullRequestLinkSummaries(
	ctx context.Context,
	owner, workspace, repository string,
	number int,
) ([]githubIssueLinkSummaryDTO, error) {
	if h.githubPullRequestLinks == nil || h.githubIssueLinks == nil {
		return nil, nil
	}

	pullLinks, err := h.githubPullRequestLinks.ListByPullRequest(
		ctx, owner, workspace, repository, number,
	)
	if err != nil {
		return nil, problem(err)
	}

	result := make([]githubIssueLinkSummaryDTO, 0, len(pullLinks))
	for _, pullLink := range pullLinks {
		issueLink, getErr := h.githubIssueLinks.GetByID(ctx, owner, pullLink.IssueLinkID)
		if getErr != nil {
			return nil, problem(getErr)
		}

		summary := githubIssueLinkSummaryDTO{
			ID: issueLink.ID, ItemID: issueLink.ItemID,
			IssueNumber: issueLink.IssueNumber, Title: issueLink.IssueTitle,
			URL: issueLink.IssueURL, State: issueLink.State, StateReason: issueLink.StateReason,
			SourceCreatedAt: sourceTime(issueLink.SourceCreatedAt),
			SourceUpdatedAt: sourceTime(issueLink.SourceUpdatedAt),
			SourceClosedAt:  githubTime(issueLink.SourceClosedAt),
			Author:          issueLink.Author, Assignees: append([]string(nil), issueLink.Assignees...),
			Labels: append([]string(nil), issueLink.Labels...), Milestone: issueLink.Milestone,
		}
		if h.organization != nil {
			if item, itemErr := h.organization.GetItem(ctx, owner, issueLink.ItemID); itemErr == nil {
				summary.ListID = item.ListID
			}
		}

		result = append(result, summary)
	}

	return result, nil
}

// syncGitHubPullRequests projects the Pull Requests synchronously. The
// interface goes through the background reconciliation instead; this endpoint
// stays for scripts and keeps reporting per-repository failures.
func (h *Handler) syncGitHubPullRequests(
	ctx context.Context,
	in *githubPullRequestSyncInput,
) (*githubPullRequestSyncOutput, error) {
	if h.githubPullRequests == nil || h.organization == nil {
		return nil, huma.NewError(http.StatusServiceUnavailable, "Synchronisation GitHub indisponible.")
	}

	owner, connection, token, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	report := githubSyncReport{}
	if err := h.runGitHubPullRequestSync(ctx, owner, connection, token, in.Body.Repository, &report); err != nil {
		return nil, err
	}

	for _, failure := range report.Errors {
		h.saveGitHubSyncError(ctx, connection.ID, failure.Repository, failure.Message)
	}

	output := &githubPullRequestSyncOutput{}
	output.Body.Synced, output.Body.Skipped = report.PullRequests, report.PullRequestsSkipped

	return output, nil
}

// runGitHubPullRequestSync projects every authorized repository. A repository,
// review or check failure is reported without stopping the other Pull Requests.
func (h *Handler) runGitHubPullRequestSync(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	token, requested string,
	report *githubSyncReport,
) error {
	if h.githubPullRequests == nil || h.organization == nil {
		return huma.NewError(http.StatusServiceUnavailable, "Synchronisation GitHub indisponible.")
	}

	repositories := make([]string, 0)
	if repository := normalizeGitHubRepository(requested); repository != "" {
		repositories = append(repositories, repository)
	} else {
		for repository := range allowedGitHubRepositories(connection) {
			repositories = append(repositories, repository)
		}

		sort.Strings(repositories)
	}

	mappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return huma.NewError(http.StatusUnprocessableEntity, "Le mapping GitHub est invalide.")
	}

	for _, repository := range repositories {
		if err := ctx.Err(); err != nil {
			report.fail(repository, "Synchronisation des Pull Requests interrompue : "+err.Error())

			return nil
		}

		workspace, getErr := h.githubPullRequestWorkspace(ctx, owner, connection, mappings, repository)
		if getErr != nil {
			report.fail(repository, getErr.Error())

			continue
		}

		if workspace == "" {
			report.PullRequestsSkipped++

			continue
		}

		if err := h.syncGitHubRepositoryPullRequests(
			ctx, owner, workspace, connection, token, repository, report,
		); err != nil {
			report.fail(repository, err.Error())
		}
	}

	return nil
}

func (h *Handler) syncGitHubRepositoryPullRequests(
	ctx context.Context,
	owner, workspace string,
	connection connector.Connector,
	token, repository string,
	report *githubSyncReport,
) error {
	parts := strings.SplitN(repository, "/", 2)

	values, err := h.githubAPIClient().ListPullRequests(ctx, token, parts[0], parts[1])
	if err != nil {
		return githubCallFailure("Pull Requests GitHub inaccessibles", err)
	}

	known, err := h.githubPullRequests.List(ctx, owner, workspace, github.PullRequestFilter{Repository: repository})
	if err != nil {
		return fmt.Errorf("projection des Pull Requests illisible : %w", err)
	}

	previous := make(map[int]github.PullRequest, len(known))
	for _, value := range known {
		previous[value.Number] = value
	}

	for _, pullRequest := range values {
		var known *github.PullRequest
		if old, ok := previous[pullRequest.Number]; ok {
			known = &old
		}

		value := githubPullRequestProjection(owner, workspace, connection.ID, repository, pullRequest, known)

		// A Pull Request unchanged since the last projection keeps its review and
		// checks: re-reading them costs two GitHub calls per Pull Request.
		if old, ok := previous[pullRequest.Number]; !ok || !old.UpdatedAt.Equal(value.UpdatedAt) ||
			old.HeadSHA != value.HeadSHA {
			h.refreshGitHubPullRequestStatus(ctx, token, parts[0], parts[1], &value, report)
		}

		if err := h.githubPullRequests.Upsert(ctx, value); err != nil {
			report.fail(repository, fmt.Sprintf("Pull Request #%d non enregistrée : %v", value.Number, err))

			continue
		}

		report.PullRequests++
	}

	return nil
}

func (h *Handler) refreshGitHubPullRequestStatus(
	ctx context.Context,
	token, owner, name string,
	value *github.PullRequest,
	report *githubSyncReport,
) {
	reviews, err := h.githubAPIClient().ListPullRequestReviews(ctx, token, owner, name, value.Number)
	if err != nil {
		report.fail(
			value.Repository,
			fmt.Sprintf("Reviews de la Pull Request #%d inaccessibles : %v", value.Number, err),
		)
	} else {
		value.ReviewState = githubReviewState(reviews)
	}

	if strings.TrimSpace(value.HeadSHA) == "" {
		return
	}

	checks, err := h.githubAPIClient().ListCheckRuns(ctx, token, owner, name, value.HeadSHA)
	if err != nil {
		report.fail(
			value.Repository,
			fmt.Sprintf("Checks de la Pull Request #%d inaccessibles : %v", value.Number, err),
		)
	} else {
		value.ChecksState = githubChecksState(checks)
		h.saveGitHubCheckRuns(ctx, value.OwnerID, value.Repository, checks)
	}
}

// githubPullRequestWorkspace is the Girdra space holding the Pull Requests of a
// repository: the connector's, else the space of the mapped list. An empty
// result means the repository is shown nowhere.
func (h *Handler) githubPullRequestWorkspace(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	mappings map[string]string,
	repository string,
) (string, error) {
	if connection.Workspace != "" || mappings[repository] == "" {
		return connection.Workspace, nil
	}

	list, err := h.organization.GetList(ctx, owner, mappings[repository])
	if err != nil {
		return "", fmt.Errorf("liste Girdra du mapping inaccessible : %w", err)
	}

	return list.SpaceID, nil
}

// githubPullRequestProjection builds the read model of a Pull Request read
// from the API or a webhook; the review and checks states of the known
// projection are kept, only the dedicated reads refresh them.
func githubPullRequestProjection(
	owner, workspace, connectorID, repository string,
	pullRequest platformgithub.PullRequest,
	known *github.PullRequest,
) github.PullRequest {
	value := github.NewPullRequest(owner, workspace, connectorID, repository, pullRequest.Number, nowUTC())
	value.NodeID, value.Title, value.Body, value.URL = pullRequest.NodeID, pullRequest.Title, pullRequest.Body, pullRequest.HTMLURL
	value.State, value.Draft = pullRequest.State, pullRequest.Draft
	value.Author, value.BaseRef, value.HeadRef, value.HeadSHA = pullRequest.Author.Login, pullRequest.Base.Ref, pullRequest.Head.Ref, pullRequest.Head.SHA
	value.MergeCommitSHA = pullRequest.MergeCommitSHA
	value.CreatedAt, value.UpdatedAt = pullRequest.CreatedAt.UTC(), pullRequest.UpdatedAt.UTC()
	value.ClosedAt, value.MergedAt = pullRequest.ClosedAt, pullRequest.MergedAt
	value.Merged = pullRequest.Merged || pullRequest.MergedAt != nil
	value.ReviewState, value.ChecksState = githubPendingState, githubPendingState

	if known != nil {
		value.ID = known.ID
		value.ReviewState, value.ChecksState = known.ReviewState, known.ChecksState
	}

	return value
}

const githubPendingState = "pending"

func githubReviewState(values []platformgithub.PullRequestReview) string {
	for _, value := range values {
		if strings.EqualFold(value.State, "changes_requested") {
			return "changes_requested"
		}
	}

	for _, value := range values {
		if strings.EqualFold(value.State, "approved") {
			return "approved"
		}
	}

	return githubPendingState
}

func githubChecksState(values []platformgithub.CheckRun) string {
	if len(values) == 0 {
		return githubPendingState
	}

	for _, value := range values {
		if !strings.EqualFold(value.Status, "completed") {
			return githubPendingState
		}

		if !strings.EqualFold(value.Conclusion, "success") &&
			!strings.EqualFold(value.Conclusion, "neutral") &&
			!strings.EqualFold(value.Conclusion, "skipped") {
			return "failure"
		}
	}

	return "success"
}
