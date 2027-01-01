package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

type githubPullRequestLinkDTO struct {
	ID                string `json:"id"`
	WorkspaceID       string `json:"workspaceId"`
	ConnectorID       string `json:"connectorId"`
	Repository        string `json:"repository"`
	PullRequestNumber int    `json:"pullRequestNumber"`
	PullRequestNodeID string `json:"pullRequestNodeId"`
	PullRequestTitle  string `json:"pullRequestTitle"`
	PullRequestURL    string `json:"pullRequestUrl"`
	State             string `json:"state"`
	Merged            bool   `json:"merged"`
	IssueLinkID       string `json:"issueLinkId"`
	CreatedAt         string `json:"createdAt"`
	UpdatedAt         string `json:"updatedAt"`
}

func githubPullRequestLinkView(value github.PullRequestLink) githubPullRequestLinkDTO {
	return githubPullRequestLinkDTO{
		ID:                value.ID,
		WorkspaceID:       value.WorkspaceID,
		ConnectorID:       value.ConnectorID,
		Repository:        value.Repository,
		PullRequestNumber: value.PullRequestNumber,
		PullRequestNodeID: value.PullRequestNodeID,
		PullRequestTitle:  value.PullRequestTitle,
		PullRequestURL:    value.PullRequestURL,
		State:             value.State,
		Merged:            value.Merged,
		IssueLinkID:       value.IssueLinkID,
		CreatedAt:         value.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
		UpdatedAt:         value.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
	}
}

type githubPullRequestLinksQuery struct {
	Workspace string `query:"workspaceId"`
}

type githubPullRequestLinkInput struct {
	Workspace         string   `json:"workspaceId"`
	ConnectorID       string   `json:"connectorId"`
	Repository        string   `json:"repository"`
	PullRequestNumber int      `json:"pullRequestNumber"`
	IssueLinkIDs      []string `json:"issueLinkIds"`
}

type githubPullRequestLinksOutput struct {
	Body []githubPullRequestLinkDTO
}

func (h *Handler) registerGitHubPullRequests(api huma.API) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/github/pull-request-links",
		"list-github-pull-request-links",
		h.listGitHubPullRequestLinks,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/github/pull-request-links",
		"link-github-pull-request",
		h.linkGitHubPullRequest,
	)
	registerGitHubPullRequestProjection(api, h)
	registerGitHubReconciliation(api, h)
	registerGitHubActionsOverview(api, h)
	registerGitHubAppGrant(api, h)
}

func (h *Handler) listGitHubPullRequestLinks(
	ctx context.Context,
	in *githubPullRequestLinksQuery,
) (*githubPullRequestLinksOutput, error) {
	if h.githubPullRequestLinks == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.GitHubLinksUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	values, err := h.githubPullRequestLinks.List(ctx, owner, in.Workspace)
	if err != nil {
		return nil, problem(err)
	}

	result := make([]githubPullRequestLinkDTO, 0, len(values))
	for _, value := range values {
		result = append(result, githubPullRequestLinkView(value))
	}

	return &githubPullRequestLinksOutput{Body: result}, nil
}

func (h *Handler) linkGitHubPullRequest(
	ctx context.Context,
	in *struct{ Body githubPullRequestLinkInput },
) (*githubPullRequestLinksOutput, error) {
	if h.githubPullRequestLinks == nil || h.githubIssueLinks == nil || h.connectors == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.GitHubLinksUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	if in.Body.PullRequestNumber < 1 || len(in.Body.IssueLinkIDs) == 0 {
		return nil, httpproblem.New(http.StatusBadRequest, message.GitHubPullRequestLinkIncomplete)
	}

	connection, err := h.connectors.Get(ctx, owner, in.Body.ConnectorID)
	if err != nil || connection.Status != connector.StatusActive ||
		connection.ArchivedAt != nil || !connection.AllowsRepository(in.Body.Repository) {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubConnectorUnavailable)
	}

	repository := normalizeGitHubRepository(in.Body.Repository)

	issueLinks, err := h.githubIssueLinks.List(ctx, owner, in.Body.Workspace)
	if err != nil {
		return nil, githubLinkProblem(err)
	}

	byID := make(map[string]github.IssueLink, len(issueLinks))
	for _, link := range issueLinks {
		byID[link.ID] = link
	}

	for _, id := range in.Body.IssueLinkIDs {
		link, ok := byID[id]
		if !ok || link.Repository != repository {
			return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubIssueOtherRepository)
		}
	}

	parts := strings.SplitN(repository, "/", 2)

	pullRequest, err := (platformgithub.Client{}).GetPullRequest(
		ctx,
		connection.Secrets["accessToken"],
		parts[0],
		parts[1],
		in.Body.PullRequestNumber,
	)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadGateway, message.GitHubPullRequestUnavailable)
	}

	result := make([]githubPullRequestLinkDTO, 0, len(in.Body.IssueLinkIDs))
	for _, id := range in.Body.IssueLinkIDs {
		link := github.NewPullRequestLink(
			owner,
			in.Body.Workspace,
			connection.ID,
			repository,
			pullRequest.Number,
			pullRequest.NodeID,
			pullRequest.Title,
			pullRequest.HTMLURL,
			pullRequest.State,
			pullRequest.Merged,
			id,
			nowUTC(),
		)
		if err := h.githubPullRequestLinks.Create(ctx, link); err != nil {
			return nil, httpproblem.New(http.StatusConflict, message.GitHubPullRequestLinkDuplicate)
		}

		result = append(result, githubPullRequestLinkView(link))
	}

	return &githubPullRequestLinksOutput{Body: result}, nil
}
