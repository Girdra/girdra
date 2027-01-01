package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/productivity"
)

type githubIssueLinkDTO struct {
	ID              string   `json:"id"`
	WorkspaceID     string   `json:"workspaceId"`
	ItemID          string   `json:"itemId"`
	ConnectorID     string   `json:"connectorId"`
	Repository      string   `json:"repository"`
	IssueNumber     int      `json:"issueNumber"`
	IssueNodeID     string   `json:"issueNodeId"`
	IssueTitle      string   `json:"issueTitle"`
	IssueURL        string   `json:"issueUrl"`
	State           string   `json:"state"`
	StateReason     string   `json:"stateReason,omitempty"`
	SourceCreatedAt string   `json:"sourceCreatedAt,omitempty"`
	SourceUpdatedAt string   `json:"sourceUpdatedAt,omitempty"`
	SourceClosedAt  string   `json:"sourceClosedAt,omitempty"`
	Author          string   `json:"author,omitempty"`
	Assignees       []string `json:"assignees,omitempty"`
	Labels          []string `json:"labels,omitempty"`
	Milestone       string   `json:"milestone,omitempty"`
	Version         uint64   `json:"version"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
}

func githubIssueLinkView(value github.IssueLink) githubIssueLinkDTO {
	return githubIssueLinkDTO{
		ID:              value.ID,
		WorkspaceID:     value.WorkspaceID,
		ItemID:          value.ItemID,
		ConnectorID:     value.ConnectorID,
		Repository:      value.Repository,
		IssueNumber:     value.IssueNumber,
		IssueNodeID:     value.IssueNodeID,
		IssueTitle:      value.IssueTitle,
		IssueURL:        value.IssueURL,
		State:           value.State,
		StateReason:     value.StateReason,
		SourceCreatedAt: sourceTime(value.SourceCreatedAt),
		SourceUpdatedAt: sourceTime(value.SourceUpdatedAt),
		SourceClosedAt:  githubTime(value.SourceClosedAt),
		Author:          value.Author,
		Assignees:       append([]string(nil), value.Assignees...),
		Labels:          append([]string(nil), value.Labels...),
		Milestone:       value.Milestone,
		Version:         value.Version,
		CreatedAt:       value.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
		UpdatedAt:       value.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z07:00"),
	}
}

func sourceTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}

	return value.UTC().Format(time.RFC3339)
}

type githubIssueLinksQuery struct {
	Workspace string `query:"workspaceId"`
}

type githubIssueLinkInput struct {
	Workspace   string `json:"workspaceId"`
	ItemID      string `json:"itemId"`
	ConnectorID string `json:"connectorId"`
	Repository  string `json:"repository"`
	IssueNumber int    `json:"issueNumber"`
}

type githubIssueCreateInput struct {
	Body struct {
		Workspace   string `json:"workspaceId"`
		ItemID      string `json:"itemId"`
		ConnectorID string `json:"connectorId"`
		Repository  string `json:"repository"`
		Title       string `json:"title" required:"false"`
		Description string `json:"description" required:"false"`
	}
}

type githubIssueLinksOutput struct {
	Body []githubIssueLinkDTO
}

type githubIssueLinkOutput struct {
	Body githubIssueLinkDTO
}

func (h *Handler) registerGitHubLinks(api huma.API) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/github/issue-links",
		"list-github-issue-links",
		h.listGitHubIssueLinks,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/github/issue-links",
		"link-github-issue",
		h.linkGitHubIssue,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/github/issues",
		"create-github-issue-from-item",
		h.createGitHubIssue,
	)
}

func (h *Handler) listGitHubIssueLinks(
	ctx context.Context,
	in *githubIssueLinksQuery,
) (*githubIssueLinksOutput, error) {
	if h.githubIssueLinks == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.GitHubLinksUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	values, err := h.githubIssueLinks.List(ctx, owner, in.Workspace)
	if err != nil {
		return nil, githubLinkProblem(err)
	}

	result := make([]githubIssueLinkDTO, 0, len(values))
	for _, value := range values {
		result = append(result, githubIssueLinkView(value))
	}

	return &githubIssueLinksOutput{Body: result}, nil
}

func (h *Handler) linkGitHubIssue(
	ctx context.Context,
	in *struct{ Body githubIssueLinkInput },
) (*githubIssueLinkOutput, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	if in.Body.IssueNumber < 1 {
		return nil, httpproblem.New(http.StatusBadRequest, message.GitHubIssueNumberInvalid)
	}

	item, connection, repository, err := h.githubLinkContext(
		ctx,
		owner,
		in.Body.Workspace,
		in.Body.ItemID,
		in.Body.ConnectorID,
		in.Body.Repository,
	)
	if err != nil {
		return nil, githubLinkProblem(err)
	}

	client := platformgithub.Client{}

	issue, err := client.GetIssue(
		ctx,
		connection.Secrets["accessToken"],
		strings.Split(repository, "/")[0],
		strings.Split(repository, "/")[1],
		in.Body.IssueNumber,
	)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadGateway, message.GitHubIssueUnavailable)
	}

	link, err := github.NewIssueLink(
		owner,
		in.Body.Workspace,
		item.ID,
		connection.ID,
		repository,
		issue.Number,
		issue.NodeID,
		issue.Title,
		issue.HTMLURL,
		issue.State,
		nowUTC(),
	)
	if err != nil {
		return nil, githubLinkProblem(err)
	}

	applyGitHubIssueSource(&link, issue)

	value, err := h.githubIssueLinks.Create(ctx, link)
	if err != nil {
		return nil, githubLinkProblem(err)
	}

	return &githubIssueLinkOutput{Body: githubIssueLinkView(value)}, nil
}

func (h *Handler) createGitHubIssue(
	ctx context.Context,
	in *githubIssueCreateInput,
) (*githubIssueLinkOutput, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, err
	}

	item, connection, repository, err := h.githubLinkContext(
		ctx,
		owner,
		in.Body.Workspace,
		in.Body.ItemID,
		in.Body.ConnectorID,
		in.Body.Repository,
	)
	if err != nil {
		return nil, githubLinkProblem(err)
	}

	client := platformgithub.Client{}

	title := strings.TrimSpace(in.Body.Title)
	if title == "" {
		title = item.Title
	}

	description := in.Body.Description
	if description == "" {
		description = item.Description
	}

	parts := strings.Split(repository, "/")

	issue, err := client.CreateIssue(
		ctx,
		connection.Secrets["accessToken"],
		parts[0],
		parts[1],
		title,
		description,
	)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadGateway, message.GitHubIssueNotCreated)
	}

	link, err := github.NewIssueLink(
		owner,
		in.Body.Workspace,
		item.ID,
		connection.ID,
		repository,
		issue.Number,
		issue.NodeID,
		issue.Title,
		issue.HTMLURL,
		issue.State,
		nowUTC(),
	)
	if err != nil {
		return nil, githubLinkProblem(err)
	}

	applyGitHubIssueSource(&link, issue)

	value, err := h.githubIssueLinks.Create(ctx, link)
	if err != nil {
		return nil, githubLinkProblem(err)
	}

	return &githubIssueLinkOutput{Body: githubIssueLinkView(value)}, nil
}

func (h *Handler) githubLinkContext(
	ctx context.Context,
	owner, workspace, itemID, connectorID, repository string,
) (productivity.Item, connector.Connector, string, error) {
	if h.organization == nil || h.connectors == nil || h.githubIssueLinks == nil {
		return productivity.Item{}, connector.Connector{}, "", errors.New(
			"GitHub link services are unavailable",
		)
	}

	item, err := h.organization.GetItem(ctx, owner, itemID)
	if err != nil || item.OwnerID != owner {
		return productivity.Item{}, connector.Connector{}, "", connector.ErrNotFound
	}

	list, err := h.organization.GetList(ctx, owner, item.ListID)
	if err != nil || (workspace != "" && list.SpaceID != workspace) {
		return productivity.Item{}, connector.Connector{}, "", connector.ErrInvalid
	}

	connection, err := h.connectors.Get(ctx, owner, connectorID)
	if err != nil {
		return productivity.Item{}, connector.Connector{}, "", connector.ErrNotFound
	}

	if connection.Provider != githubProvider || connection.Status != connector.StatusActive ||
		connection.ArchivedAt != nil || !connection.AllowsRepository(repository) ||
		(connection.Scope == connector.ScopeWorkspace && connection.Workspace != workspace) {
		return productivity.Item{}, connector.Connector{}, "", connector.ErrInvalid
	}

	parts := strings.Split(repository, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" ||
		connection.Secrets["accessToken"] == "" {
		return productivity.Item{}, connector.Connector{}, "", connector.ErrInvalid
	}

	installationID, err := githubRepositoryInstallationID(connection, repository)
	if err != nil || installationID < 1 {
		return productivity.Item{}, connector.Connector{}, "", connector.ErrInvalid
	}

	repositories, err := h.githubAPIClient().InstallationRepositories(
		ctx,
		connection.Secrets["accessToken"],
		installationID,
	)
	if err != nil {
		return productivity.Item{}, connector.Connector{}, "", err
	}

	authorized := false

	for _, item := range repositories {
		if strings.EqualFold(item.FullName, repository) {
			authorized = true

			break
		}
	}

	if !authorized {
		return productivity.Item{}, connector.Connector{}, "", connector.ErrInvalid
	}

	return item, connection, strings.ToLower(parts[0]) + "/" + parts[1], nil
}

func githubLinkProblem(err error) error {
	switch {
	case errors.Is(err, github.ErrIssueLinkNotFound):
		return httpproblem.New(http.StatusNotFound, message.GitHubLinkNotFound)
	case errors.Is(err, github.ErrIssueLinkConflict):
		return httpproblem.New(http.StatusConflict, message.GitHubLinkDuplicate)
	case errors.Is(err, github.ErrIssueLinkInvalid), errors.Is(err, connector.ErrInvalid):
		return httpproblem.New(http.StatusUnprocessableEntity, message.GitHubLinkInvalid)
	default:
		return httpproblem.New(http.StatusInternalServerError, message.InternalError)
	}
}

func nowUTC() time.Time { return time.Now().UTC() }

// githubRepositoryInstallationID is the installation that serves a repository of the connector: the one
// recorded for it, or the only installation of a connector chosen before several were supported.
func githubRepositoryInstallationID(connection connector.Connector, repository string) (int64, error) {
	var byRepository map[string]int64
	if raw := strings.TrimSpace(connection.Config["repositoryInstallations"]); raw != "" {
		if err := json.Unmarshal([]byte(raw), &byRepository); err != nil {
			return 0, err
		}
	}

	if id, ok := byRepository[strings.ToLower(strings.TrimSpace(repository))]; ok {
		return id, nil
	}

	return strconv.ParseInt(connection.Config["installationId"], 10, 64)
}
