package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/message"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

type githubConnectorInstallationDTO struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

type githubConnectorRepositoryDTO struct {
	ID       int64  `json:"id"`
	NodeID   string `json:"nodeId"`
	FullName string `json:"fullName"`
	Private  bool   `json:"private"`
}

type githubConnectorInstallationsOutput struct {
	Body []githubConnectorInstallationDTO
}

type githubConnectorRepositoriesOutput struct {
	Body []githubConnectorRepositoryDTO
}

type githubConnectorInstallationInput struct {
	ID             string `path:"id"`
	InstallationID int64  `path:"installationId" minimum:"1"`
}

type githubConnectorConfigureInput struct {
	ID   string `path:"id"`
	Body struct {
		Version        uint64   `json:"version" minimum:"1"`
		InstallationID int64    `json:"installationId" minimum:"1"`
		Repositories   []string `json:"repositories" minItems:"1"`
	}
}

func (h *Handler) registerGitHubConnectorOptions(api huma.API) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/{id}/github/installations",
		"list-github-connector-installations",
		h.listGitHubConnectorInstallations,
	)
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/{id}/github/installations/{installationId}/repositories",
		"list-github-connector-repositories",
		h.listGitHubConnectorRepositories,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/{id}/github/configure",
		"configure-github-connector",
		h.configureGitHubConnector,
	)
	registerGitHubListMappings(api, h)
	registerGitHubIssueSync(api, h)
}

func (h *Handler) listGitHubConnectorInstallations(
	ctx context.Context,
	in *struct {
		ID string `path:"id"`
	},
) (*githubConnectorInstallationsOutput, error) {
	_, _, token, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	client := h.githubAPIClient()

	installations, err := client.Installations(ctx, token)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadGateway, message.GitHubInstallationsUnavailable)
	}

	result := make([]githubConnectorInstallationDTO, 0, len(installations))
	for _, installation := range installations {
		result = append(result, githubConnectorInstallationDTO{
			ID:    installation.ID,
			Login: installation.Account.Login,
		})
	}

	if len(result) == 0 {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubInstallationMissing)
	}

	return &githubConnectorInstallationsOutput{Body: result}, nil
}

func (h *Handler) listGitHubConnectorRepositories(
	ctx context.Context,
	in *githubConnectorInstallationInput,
) (*githubConnectorRepositoriesOutput, error) {
	_, _, token, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	repositories, err := h.githubAPIClient().InstallationRepositories(
		ctx,
		token,
		in.InstallationID,
	)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadGateway, message.GitHubRepositoriesUnavailable)
	}

	result := make([]githubConnectorRepositoryDTO, 0, len(repositories))
	for _, repository := range repositories {
		result = append(result, githubConnectorRepositoryDTO{
			ID:       repository.ID,
			NodeID:   repository.NodeID,
			FullName: repository.FullName,
			Private:  repository.Private,
		})
	}

	return &githubConnectorRepositoriesOutput{Body: result}, nil
}

func (h *Handler) configureGitHubConnector(
	ctx context.Context,
	in *githubConnectorConfigureInput,
) (*connectorOutput, error) {
	owner, connection, token, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	installations, err := h.githubAPIClient().Installations(ctx, token)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadGateway, message.GitHubInstallationsUnavailable)
	}

	var selectedInstallation *platformgithub.Installation

	for index := range installations {
		if installations[index].ID == in.Body.InstallationID {
			selectedInstallation = &installations[index]

			break
		}
	}

	if selectedInstallation == nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubInstallationRefused)
	}

	available, err := h.githubAPIClient().InstallationRepositories(
		ctx,
		token,
		in.Body.InstallationID,
	)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadGateway, message.GitHubRepositoriesUnavailable)
	}

	availableByName := make(map[string]string, len(available))
	for _, repository := range available {
		normalized := normalizeGitHubRepository(repository.FullName)
		if normalized != "" {
			availableByName[normalized] = repository.FullName
		}
	}

	selected := make([]string, 0, len(in.Body.Repositories))

	seen := make(map[string]struct{}, len(in.Body.Repositories))
	for _, value := range in.Body.Repositories {
		normalized := normalizeGitHubRepository(value)
		if normalized == "" {
			return nil, httpproblem.New(http.StatusBadRequest, message.GitHubRepositoryInvalid)
		}

		repository, ok := availableByName[normalized]
		if !ok {
			return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryNotInstalled)
		}

		if _, ok := seen[normalized]; ok {
			continue
		}

		seen[normalized] = struct{}{}

		selected = append(selected, repository)
	}

	if len(selected) == 0 {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryRequired)
	}

	value, err := h.connectors.UpdateProvider(
		ctx,
		owner,
		connection.ID,
		in.Body.Version,
		connection.Workspace,
		connection.Type,
		connection.Provider,
		connection.Scope,
		connector.StatusActive,
		map[string]string{
			"installationId": strconv.FormatInt(selectedInstallation.ID, 10),
			"accountLogin":   selectedInstallation.Account.Login,
			"repositories":   strings.Join(selected, ","),
		},
		nil,
	)
	if err != nil {
		return nil, connectorProblem(err)
	}

	return &connectorOutput{Body: connectorView(value)}, nil
}

func (h *Handler) githubConnectorContext(
	ctx context.Context,
	id string,
) (string, connector.Connector, string, error) {
	owner, connection, err := h.githubConnector(ctx, id)
	if err != nil {
		return "", connector.Connector{}, "", err
	}

	connection, token, err := h.githubAccessToken(ctx, owner, connection)
	if err != nil {
		return "", connector.Connector{}, "", err
	}

	return owner, connection, token, nil
}

// githubConnector loads an available GitHub connector of the current user
// without requiring a valid GitHub token.
func (h *Handler) githubConnector(ctx context.Context, id string) (string, connector.Connector, error) {
	if h.connectors == nil {
		return "", connector.Connector{}, httpproblem.New(http.StatusServiceUnavailable, message.ConnectorsUnavailable)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return "", connector.Connector{}, err
	}

	connection, err := h.connectors.Get(ctx, owner, id)
	if err != nil || connection.Provider != connector.ProviderGitHub ||
		connection.ArchivedAt != nil {
		return "", connector.Connector{}, httpproblem.New(http.StatusNotFound, message.ConnectorNotFound)
	}

	if connection.Status != connector.StatusPending && connection.Status != connector.StatusActive {
		return "", connector.Connector{}, httpproblem.New(
			http.StatusUnprocessableEntity,
			message.GitHubConnectorUnavailable,
		)
	}

	return owner, connection, nil
}

func (h *Handler) githubAPIClient() platformgithub.Client {
	return platformgithub.Client{
		APIBaseURL: h.githubAPIBaseURL,
	}
}

func normalizeGitHubRepository(value string) string {
	parts := strings.Split(strings.TrimSpace(value), "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return ""
	}

	return strings.ToLower(strings.TrimSpace(parts[0])) + "/" +
		strings.ToLower(strings.TrimSpace(parts[1]))
}
