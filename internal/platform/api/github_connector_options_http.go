package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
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
		Version uint64 `json:"version" minimum:"1"`
		// Installations gives the repositories chosen in each installation: a connector can serve the personal
		// account and several organizations.
		Installations []githubConnectorInstallationChoice `json:"installations" required:"false"`
		// InstallationID and Repositories choose the repositories of a single installation.
		InstallationID int64    `json:"installationId" required:"false" minimum:"1"`
		Repositories   []string `json:"repositories" required:"false"`
	}
}

type githubConnectorInstallationChoice struct {
	InstallationID int64    `json:"installationId" minimum:"1"`
	Repositories   []string `json:"repositories"               minItems:"1"`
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

	choices := in.Body.Installations
	if len(choices) == 0 && in.Body.InstallationID > 0 {
		choices = []githubConnectorInstallationChoice{
			{InstallationID: in.Body.InstallationID, Repositories: in.Body.Repositories},
		}
	}

	if len(choices) == 0 {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryRequired)
	}

	installations, err := h.githubAPIClient().Installations(ctx, token)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadGateway, message.GitHubInstallationsUnavailable)
	}

	selection, err := h.githubConnectorSelection(ctx, token, installations, choices)
	if err != nil {
		return nil, err
	}

	config := map[string]string{
		"installationId":          strconv.FormatInt(selection.installations[0].ID, 10),
		"accountLogin":            selection.installations[0].Account.Login,
		"repositories":            strings.Join(selection.repositories, ","),
		"repositoryInstallations": selection.byRepository,
	}

	// Each selected installation is flagged, and the flag of an installation no longer selected is cleared.
	for key := range connection.Config {
		if connector.IsGitHubInstallationFlag(key) {
			config[key] = ""
		}
	}

	for _, installation := range selection.installations {
		config[connector.GitHubInstallationFlag(strconv.FormatInt(installation.ID, 10))] = "1"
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
		config,
		nil,
	)
	if err != nil {
		return nil, connectorProblem(err)
	}

	return &connectorOutput{Body: connectorView(value)}, nil
}

// githubConnectorSelectionResult is the validated choice: the installations in the order of the request, the
// repositories of all of them and the installation of each repository, as JSON.
type githubConnectorSelectionResult struct {
	installations []platformgithub.Installation
	repositories  []string
	byRepository  string
}

func (h *Handler) githubConnectorSelection(
	ctx context.Context,
	token string,
	installations []platformgithub.Installation,
	choices []githubConnectorInstallationChoice,
) (githubConnectorSelectionResult, error) {
	result := githubConnectorSelectionResult{}
	byRepository := map[string]int64{}
	seenInstallations := map[int64]struct{}{}

	for _, choice := range choices {
		if _, ok := seenInstallations[choice.InstallationID]; ok {
			return result, httpproblem.New(http.StatusBadRequest, message.GitHubRepositoryInvalid)
		}

		seenInstallations[choice.InstallationID] = struct{}{}

		index := slices.IndexFunc(installations, func(value platformgithub.Installation) bool {
			return value.ID == choice.InstallationID
		})
		if index < 0 {
			return result, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubInstallationRefused)
		}

		available, err := h.githubAPIClient().InstallationRepositories(ctx, token, choice.InstallationID)
		if err != nil {
			return result, httpproblem.New(http.StatusBadGateway, message.GitHubRepositoriesUnavailable)
		}

		availableByName := make(map[string]string, len(available))

		for _, repository := range available {
			if normalized := normalizeGitHubRepository(repository.FullName); normalized != "" {
				availableByName[normalized] = repository.FullName
			}
		}

		added := 0

		for _, value := range choice.Repositories {
			normalized := normalizeGitHubRepository(value)
			if normalized == "" {
				return result, httpproblem.New(http.StatusBadRequest, message.GitHubRepositoryInvalid)
			}

			repository, ok := availableByName[normalized]
			if !ok {
				return result, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryNotInstalled)
			}

			if _, ok := byRepository[normalized]; ok {
				continue
			}

			byRepository[normalized] = choice.InstallationID

			result.repositories = append(result.repositories, repository)
			added++
		}

		if added > 0 {
			result.installations = append(result.installations, installations[index])
		}
	}

	if len(result.repositories) == 0 {
		return result, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryRequired)
	}

	encoded, err := json.Marshal(byRepository)
	if err != nil {
		return result, err
	}

	result.byRepository = string(encoded)

	return result, nil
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
