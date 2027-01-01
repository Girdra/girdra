package api

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
	"go.girdra.dev/girdra/internal/productivity"
)

const githubRepositoryListMappingsConfigKey = "repositoryListMappings"

func normalizeGitHubListMappingKeys(raw map[string]string) (map[string]string, error) {
	result := make(map[string]string, len(raw))
	for repository, listID := range raw {
		canonical := normalizeGitHubRepository(repository)
		if canonical == "" {
			return nil, errors.New("invalid repository key in GitHub list mapping")
		}

		if _, exists := result[canonical]; exists {
			return nil, errors.New("duplicate repository key in GitHub list mapping")
		}

		result[canonical] = listID
	}

	return result, nil
}

type githubListMappingDTO struct {
	Repository               string                     `json:"repository"`
	ListID                   string                     `json:"listId,omitempty"`
	ListName                 string                     `json:"listName,omitempty"`
	OpenStatusID             string                     `json:"openStatusId,omitempty"`
	OpenStatusName           string                     `json:"openStatusName,omitempty"`
	ClosedStatusID           string                     `json:"closedStatusId,omitempty"`
	ClosedStatusName         string                     `json:"closedStatusName,omitempty"`
	StatusMappingError       string                     `json:"statusMappingError,omitempty"`
	StatusMappingErrorDetail *message.Detail            `json:"statusMappingErrorDetail,omitempty"`
	WorkflowRuleError        string                     `json:"workflowRuleError,omitempty"`
	WorkflowRuleErrorDetail  *message.Detail            `json:"workflowRuleErrorDetail,omitempty"`
	Workflows                []githubWorkflowDTO        `json:"workflows"`
	WorkflowRules            []githubWorkflowStatusRule `json:"workflowRules"`
	LastEvent                *githubLastEventDTO        `json:"lastEvent,omitempty"`
}

// githubLastEventDTO is the last webhook delivery received for a repository.
type githubLastEventDTO struct {
	Event       string          `json:"event"`
	Status      string          `json:"status"`
	ReceivedAt  string          `json:"receivedAt"`
	Error       string          `json:"error,omitempty"`
	ErrorDetail *message.Detail `json:"errorDetail,omitempty"`
}

func (r *githubListMappingDTO) setStatusMappingError(err error) {
	detail := message.DetailOf(err)
	r.StatusMappingError, r.StatusMappingErrorDetail = detail.Message, codedDetail(detail)
}

func (r *githubListMappingDTO) setWorkflowRuleError(err error) {
	detail := message.DetailOf(err)
	r.WorkflowRuleError, r.WorkflowRuleErrorDetail = detail.Message, codedDetail(detail)
}

type githubListStatusDTO struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
}

type githubListChoiceDTO struct {
	ID                         string                `json:"id"`
	Name                       string                `json:"name"`
	SpaceID                    string                `json:"spaceId,omitempty"`
	PullRequestClosingStatusID string                `json:"pullRequestClosingStatusId,omitempty"`
	Statuses                   []githubListStatusDTO `json:"statuses"`
}

type githubListMappingsOutput struct {
	Body struct {
		Version  uint64                 `json:"version"`
		Mappings []githubListMappingDTO `json:"mappings"`
		Lists    []githubListChoiceDTO  `json:"lists"`
	}
}

type githubListMappingsInput struct {
	ID string `path:"id"`
}

type githubListMappingsSaveInput struct {
	ID   string `path:"id"`
	Body struct {
		Version uint64 `json:"version" minimum:"1"`
		// Repository limits the save to one repository; the stored settings of
		// the others are kept untouched. Empty replaces every repository.
		Repository     string                                `json:"repository,omitempty" required:"false"`
		Mappings       map[string]string                     `json:"mappings"`
		StatusMappings map[string]githubIssueStatusMapping   `json:"statusMappings" required:"false"`
		WorkflowRules  map[string][]githubWorkflowStatusRule `json:"workflowRules" required:"false"`
	}
}

type githubMappedListCreateInput struct {
	ID   string `path:"id"`
	Body struct {
		Version    uint64 `json:"version" minimum:"1"`
		Repository string `json:"repository"`
		Name       string `json:"name"`
	}
}

type githubMappedListCreateOutput struct {
	Body struct {
		Connector connectorDTO         `json:"connector"`
		List      organizationListBody `json:"list"`
	}
}

func registerGitHubListMappings(api huma.API, h *Handler) {
	reg(
		api,
		http.MethodGet,
		"/api/v1/connectors/{id}/github/list-mappings",
		"list-github-list-mappings",
		h.listGitHubListMappings,
	)
	reg(
		api,
		http.MethodPut,
		"/api/v1/connectors/{id}/github/list-mappings",
		"save-github-list-mappings",
		h.saveGitHubListMappings,
	)
	reg(
		api,
		http.MethodPost,
		"/api/v1/connectors/{id}/github/list-mappings/lists",
		"create-github-mapped-list",
		h.createGitHubMappedList,
	)
}

func (h *Handler) listGitHubListMappings(
	ctx context.Context,
	in *githubListMappingsInput,
) (*githubListMappingsOutput, error) {
	owner, connection, _, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	mappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubMappingInvalid)
	}

	statusMappings, err := decodeGitHubStatusMappings(connection.Config[githubRepositoryStatusMappingsConfigKey])
	if err != nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubStatusMappingInvalid)
	}

	workflowRules, err := decodeGitHubWorkflowStatusMappings(
		connection.Config[githubRepositoryWorkflowStatusMappingsConfigKey],
	)
	if err != nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRulesInvalid)
	}

	lists, err := h.availableGitHubMappingLists(ctx, owner, connection)
	if err != nil {
		return nil, problem(err)
	}

	workflows, err := h.githubWorkflowCatalogs(ctx, owner, connection)
	if err != nil {
		return nil, problem(err)
	}

	views, err := h.withLastGitHubEvents(ctx, owner, connection.ID,
		mappingViews(mappings, statusMappings, workflowRules, workflows, lists, connection))
	if err != nil {
		return nil, problem(err)
	}

	output := &githubListMappingsOutput{}
	output.Body.Version = connection.Version
	output.Body.Mappings = views
	output.Body.Lists = listChoices(lists)

	return output, nil
}

func (h *Handler) saveGitHubListMappings(
	ctx context.Context,
	in *githubListMappingsSaveInput,
) (*githubListMappingsOutput, error) {
	owner, connection, _, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	suppliedMappings, err := normalizeGitHubListMappingKeys(in.Body.Mappings)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadRequest, message.GitHubMappingRepositoryInvalid)
	}

	allowed := allowedGitHubRepositories(connection)

	suppliedStatusMappings, err := normalizeGitHubStatusMappingKeys(in.Body.StatusMappings)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadRequest, message.GitHubMappingRepositoryInvalid)
	}

	suppliedWorkflowRules, err := normalizeGitHubWorkflowStatusMappingKeys(in.Body.WorkflowRules)
	if err != nil {
		return nil, httpproblem.New(http.StatusBadRequest, message.GitHubMappingRepositoryInvalid)
	}

	if err := validateGitHubRuleRepositoryKeys(allowed, suppliedStatusMappings, suppliedWorkflowRules); err != nil {
		return nil, err
	}

	statusMappings, err := decodeGitHubStatusMappings(connection.Config[githubRepositoryStatusMappingsConfigKey])
	if err != nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubStatusMappingInvalid)
	}

	workflowRules, err := decodeGitHubWorkflowStatusMappings(
		connection.Config[githubRepositoryWorkflowStatusMappingsConfigKey],
	)
	if err != nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRulesInvalid)
	}

	workflows, err := h.githubWorkflowCatalogs(ctx, owner, connection)
	if err != nil {
		return nil, problem(err)
	}

	mappings := make(map[string]string, len(suppliedMappings))

	updatedStatusMappings := make(map[string]githubIssueStatusMapping, len(suppliedMappings))

	updatedWorkflowRules := make(map[string][]githubWorkflowStatusRule, len(suppliedMappings))

	if strings.TrimSpace(in.Body.Repository) != "" {
		repository := normalizeGitHubRepository(in.Body.Repository)

		mappings, err = otherGitHubListMappings(connection, repository, suppliedMappings)
		if err != nil {
			return nil, err
		}

		updatedStatusMappings, updatedWorkflowRules = maps.Clone(statusMappings), maps.Clone(workflowRules)

		delete(updatedStatusMappings, repository)
		delete(updatedWorkflowRules, repository)

		suppliedMappings = map[string]string{repository: suppliedMappings[repository]}
	}

	for canonical, listID := range suppliedMappings {
		if _, ok := allowed[canonical]; !ok {
			return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryRefused)
		}

		if strings.TrimSpace(listID) == "" {
			continue
		}

		statusMapping, suppliedStatusMapping := suppliedStatusMappings[canonical]
		if !suppliedStatusMapping {
			statusMapping = statusMappings[canonical]
		}

		rules, suppliedWorkflowRule := suppliedWorkflowRules[canonical]
		if !suppliedWorkflowRule {
			rules = workflowRules[canonical]
		}

		statusMapping, rules, err = h.validateRepositoryMappingConfiguration(
			ctx,
			owner,
			connection,
			canonical,
			listID,
			statusMapping,
			suppliedStatusMapping,
			workflows[canonical],
			rules,
		)
		if err != nil {
			return nil, err
		}

		mappings[canonical] = strings.TrimSpace(listID)
		updatedStatusMappings[canonical] = statusMapping
		updatedWorkflowRules[canonical] = rules
	}

	encoded, err := json.Marshal(mappings)
	if err != nil {
		return nil, httpproblem.New(http.StatusInternalServerError, message.InternalError)
	}

	statusEncoded, err := json.Marshal(updatedStatusMappings)
	if err != nil {
		return nil, httpproblem.New(http.StatusInternalServerError, message.InternalError)
	}

	workflowRulesEncoded, err := json.Marshal(updatedWorkflowRules)
	if err != nil {
		return nil, httpproblem.New(http.StatusInternalServerError, message.InternalError)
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
		connection.Status,
		map[string]string{
			githubRepositoryListMappingsConfigKey:           string(encoded),
			githubRepositoryStatusMappingsConfigKey:         string(statusEncoded),
			githubRepositoryWorkflowStatusMappingsConfigKey: string(workflowRulesEncoded),
		},
		nil,
	)
	if err != nil {
		return nil, connectorProblem(err)
	}

	statusMappings = updatedStatusMappings

	lists, err := h.availableGitHubMappingLists(ctx, owner, value)
	if err != nil {
		return nil, problem(err)
	}

	workflows, err = h.githubWorkflowCatalogs(ctx, owner, value)
	if err != nil {
		return nil, problem(err)
	}

	views, err := h.withLastGitHubEvents(ctx, owner, value.ID,
		mappingViews(mappings, statusMappings, updatedWorkflowRules, workflows, lists, value))
	if err != nil {
		return nil, problem(err)
	}

	output := &githubListMappingsOutput{}
	output.Body.Version = value.Version
	output.Body.Mappings = views
	output.Body.Lists = listChoices(lists)

	return output, nil
}

// otherGitHubListMappings returns the stored lists without the only repository
// being saved.
func otherGitHubListMappings(
	connection connector.Connector,
	repository string,
	supplied map[string]string,
) (map[string]string, error) {
	if _, ok := supplied[repository]; !ok {
		return nil, httpproblem.New(http.StatusBadRequest, message.GitHubMappingRepositoryMissing)
	}

	mappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubMappingInvalid)
	}

	delete(mappings, repository)

	return mappings, nil
}

func validateGitHubRuleRepositoryKeys(
	allowed map[string]struct{},
	statusMappings map[string]githubIssueStatusMapping,
	workflowRules map[string][]githubWorkflowStatusRule,
) error {
	for repository := range statusMappings {
		if _, ok := allowed[repository]; !ok {
			return httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryRefused)
		}
	}

	for repository := range workflowRules {
		if _, ok := allowed[repository]; !ok {
			return httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryRefused)
		}
	}

	return nil
}

func (h *Handler) validateRepositoryMappingConfiguration(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	repository, listID string,
	statusMapping githubIssueStatusMapping,
	statusMappingSupplied bool,
	workflows github.ActionWorkflows,
	rules []githubWorkflowStatusRule,
) (githubIssueStatusMapping, []githubWorkflowStatusRule, error) {
	if err := h.validateGitHubMappingList(ctx, owner, connection, listID); err != nil {
		return githubIssueStatusMapping{}, nil, err
	}

	list, err := h.organization.GetList(ctx, owner, strings.TrimSpace(listID))
	if err != nil {
		return githubIssueStatusMapping{}, nil, problem(err)
	}

	statusMapping, err = normalizeAndValidateGitHubStatusMapping(list, statusMapping, statusMappingSupplied)
	if err != nil {
		return githubIssueStatusMapping{}, nil, httpproblem.From(
			http.StatusUnprocessableEntity,
			message.GitHubStatusesRefused.Wrap(err, "repository", repository),
		)
	}

	statusMapping.Open = strings.TrimSpace(statusMapping.Open)
	statusMapping.Closed = strings.TrimSpace(statusMapping.Closed)

	rules = normalizeGitHubWorkflowStatusRules(rules)
	if err := validateGitHubWorkflowStatusRules(list, workflows, rules); err != nil {
		return githubIssueStatusMapping{}, nil, httpproblem.From(
			http.StatusUnprocessableEntity,
			message.GitHubRulesRefused.Wrap(err, "repository", repository),
		)
	}

	return statusMapping, rules, nil
}

func (h *Handler) createGitHubMappedList(
	ctx context.Context,
	in *githubMappedListCreateInput,
) (*githubMappedListCreateOutput, error) {
	owner, connection, _, err := h.githubConnectorContext(ctx, in.ID)
	if err != nil {
		return nil, err
	}

	repository := normalizeGitHubRepository(in.Body.Repository)
	if _, ok := allowedGitHubRepositories(connection)[repository]; !ok {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubRepositoryRefused)
	}

	name := strings.TrimSpace(in.Body.Name)
	if name == "" {
		return nil, httpproblem.New(http.StatusBadRequest, message.ListNameRequired)
	}

	if h.organization == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.ListsUnavailable)
	}

	spaceID := ""
	if connection.Scope == connector.ScopeWorkspace {
		spaceID = connection.Workspace
	}

	list, err := h.organization.CreateList(ctx, owner, productivity.OrganizationList{
		Name:       name,
		Domain:     "follow_up_list",
		SpaceID:    spaceID,
		Visibility: productivity.VisibilityPrivate,
	})
	if err != nil {
		return nil, problem(err)
	}

	if strings.TrimSpace(list.SpaceID) == "" {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubListWithoutSpace)
	}

	mappings, err := decodeGitHubListMappings(connection.Config[githubRepositoryListMappingsConfigKey])
	if err != nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubMappingInvalid)
	}

	mappings[repository] = list.ID

	statusMappings, err := decodeGitHubStatusMappings(connection.Config[githubRepositoryStatusMappingsConfigKey])
	if err != nil {
		return nil, httpproblem.New(http.StatusUnprocessableEntity, message.GitHubStatusMappingInvalid)
	}

	statusMappings[repository] = defaultGitHubIssueStatusMapping(list)

	encoded, err := json.Marshal(mappings)
	if err != nil {
		return nil, httpproblem.New(http.StatusInternalServerError, message.InternalError)
	}

	statusEncoded, err := json.Marshal(statusMappings)
	if err != nil {
		return nil, httpproblem.New(http.StatusInternalServerError, message.InternalError)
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
		connection.Status,
		map[string]string{
			githubRepositoryListMappingsConfigKey:   string(encoded),
			githubRepositoryStatusMappingsConfigKey: string(statusEncoded),
		},
		nil,
	)
	if err != nil {
		return nil, connectorProblem(err)
	}

	return &githubMappedListCreateOutput{
		Body: struct {
			Connector connectorDTO         `json:"connector"`
			List      organizationListBody `json:"list"`
		}{
			Connector: connectorView(value),
			List:      organizationListBodyOf(list),
		},
	}, nil
}

func (h *Handler) availableGitHubMappingLists(
	ctx context.Context,
	owner string,
	connection connector.Connector,
) ([]productivity.OrganizationList, error) {
	if h.organization == nil {
		return nil, httpproblem.New(http.StatusServiceUnavailable, message.ListsUnavailable)
	}

	archived := false

	lists, err := h.organization.ListLists(ctx, owner, productivity.OrganizationFilter{
		Archived: &archived,
	})
	if err != nil {
		return nil, err
	}

	result := make([]productivity.OrganizationList, 0, len(lists))
	for _, list := range lists {
		if list.Capability == productivity.ListCapabilityProjected ||
			(connection.Scope == connector.ScopeWorkspace && list.SpaceID != connection.Workspace) {
			continue
		}

		result = append(result, list)
	}

	return result, nil
}

func (h *Handler) validateGitHubMappingList(
	ctx context.Context,
	owner string,
	connection connector.Connector,
	listID string,
) error {
	if h.organization == nil {
		return httpproblem.New(http.StatusServiceUnavailable, message.ListsUnavailable)
	}

	list, err := h.organization.GetList(ctx, owner, listID)
	if err != nil {
		return problem(err)
	}

	if list.IsArchived() || list.Capability == productivity.ListCapabilityProjected ||
		(connection.Scope == connector.ScopeWorkspace && list.SpaceID != connection.Workspace) {
		return httpproblem.New(http.StatusUnprocessableEntity, message.GitHubListRefused)
	}

	return nil
}

func decodeGitHubListMappings(raw string) (map[string]string, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]string{}, nil
	}

	var mappings map[string]string
	if err := json.Unmarshal([]byte(raw), &mappings); err != nil || mappings == nil {
		return nil, errors.New("invalid GitHub repository list mapping")
	}

	return mappings, nil
}

func allowedGitHubRepositories(connection connector.Connector) map[string]struct{} {
	result := map[string]struct{}{}

	for repository := range strings.SplitSeq(connection.Config["repositories"], ",") {
		if canonical := normalizeGitHubRepository(repository); canonical != "" {
			result[canonical] = struct{}{}
		}
	}

	return result
}

func mappingViews(
	mappings map[string]string,
	statusMappings map[string]githubIssueStatusMapping,
	workflowRules map[string][]githubWorkflowStatusRule,
	workflows map[string]github.ActionWorkflows,
	lists []productivity.OrganizationList,
	connection connector.Connector,
) []githubListMappingDTO {
	listByID := make(map[string]productivity.OrganizationList, len(lists))
	for _, list := range lists {
		listByID[list.ID] = list
	}

	allowed := allowedGitHubRepositories(connection)

	result := make([]githubListMappingDTO, 0, len(allowed))
	for repository := range allowed {
		listID := mappings[repository]
		row := githubListMappingDTO{
			Repository:    repository,
			ListID:        listID,
			Workflows:     workflowDTOs(workflows[repository]),
			WorkflowRules: normalizeGitHubWorkflowStatusRules(workflowRules[repository]),
		}

		list, hasList := listByID[listID]
		if hasList {
			statusMapping, hasStatusMapping := statusMappings[repository]

			row = githubListMappingView(row, list, statusMapping, hasStatusMapping)
			if err := validateGitHubWorkflowStatusRules(list, workflows[repository], row.WorkflowRules); err != nil {
				row.setWorkflowRuleError(err)
			}
		} else if listID != "" {
			row.setStatusMappingError(message.GitHubListUnavailable.New())

			if len(row.WorkflowRules) > 0 {
				row.setWorkflowRuleError(message.GitHubListUnavailable.New())
			}
		}

		result = append(result, row)
	}

	slices.SortFunc(result, func(a, b githubListMappingDTO) int {
		return strings.Compare(a.Repository, b.Repository)
	})

	return result
}

// withLastGitHubEvents completes the rows from the local webhook journal,
// without calling GitHub.
func (h *Handler) withLastGitHubEvents(
	ctx context.Context,
	owner, connectorID string,
	rows []githubListMappingDTO,
) ([]githubListMappingDTO, error) {
	events, ok := h.githubEvents.(github.LatestEventRepository)
	if !ok {
		return rows, nil
	}

	repositories := make([]string, 0, len(rows))
	for _, row := range rows {
		repositories = append(repositories, row.Repository)
	}

	latest, err := events.LatestByRepository(ctx, owner, connectorID, repositories)
	if err != nil {
		return nil, err
	}

	for index := range rows {
		if event, found := latest[rows[index].Repository]; found {
			rows[index].LastEvent = &githubLastEventDTO{
				Event: event.Event, Status: string(event.Status), Error: event.LastError.Message,
				ErrorDetail: codedDetail(event.LastError),
				ReceivedAt:  event.ReceivedAt.UTC().Format(time.RFC3339),
			}
		}
	}

	return rows, nil
}

func (h *Handler) githubWorkflowCatalogs(
	ctx context.Context,
	owner string,
	connection connector.Connector,
) (map[string]github.ActionWorkflows, error) {
	result := make(map[string]github.ActionWorkflows)
	if h.githubActions == nil {
		return result, nil
	}

	for repository := range allowedGitHubRepositories(connection) {
		catalog, err := h.githubActions.GetWorkflows(ctx, owner, repository)
		if err != nil {
			return nil, err
		}

		result[repository] = catalog
	}

	return result, nil
}

func workflowDTOs(catalog github.ActionWorkflows) []githubWorkflowDTO {
	result := make([]githubWorkflowDTO, 0, len(catalog.Workflows))
	for _, workflow := range catalog.Workflows {
		result = append(result, githubWorkflowDTO{
			ID: workflow.ID, Name: workflow.Name, Path: workflow.Path,
			State: workflow.State, URL: workflow.URL,
		})
	}

	return result
}

func githubListMappingView(
	row githubListMappingDTO,
	list productivity.OrganizationList,
	statusMapping githubIssueStatusMapping,
	hasStatusMapping bool,
) githubListMappingDTO {
	row.ListName = list.Name
	if !hasStatusMapping {
		statusMapping = defaultGitHubIssueStatusMapping(list)
	}

	row.OpenStatusID = statusMapping.Open

	row.ClosedStatusID = statusMapping.Closed
	for _, status := range list.EffectiveStatuses() {
		if status.ID == statusMapping.Open {
			row.OpenStatusName = status.Name
		}

		if status.ID == statusMapping.Closed {
			row.ClosedStatusName = status.Name
		}
	}

	if _, err := normalizeAndValidateGitHubStatusMapping(list, statusMapping, hasStatusMapping); err != nil {
		row.setStatusMappingError(err)
	}

	return row
}

func listChoices(lists []productivity.OrganizationList) []githubListChoiceDTO {
	result := make([]githubListChoiceDTO, 0, len(lists))
	for _, list := range lists {
		choice := githubListChoiceDTO{
			ID:                         list.ID,
			Name:                       list.Name,
			SpaceID:                    list.SpaceID,
			PullRequestClosingStatusID: list.PullRequestClosingStatusID,
			Statuses:                   make([]githubListStatusDTO, 0),
		}
		for _, status := range list.EffectiveStatuses() {
			choice.Statuses = append(choice.Statuses, githubListStatusDTO{
				ID: status.ID, Name: status.Name, Group: string(status.Group),
			})
		}

		result = append(result, choice)
	}

	slices.SortFunc(result, func(a, b githubListChoiceDTO) int {
		return strings.Compare(a.Name, b.Name)
	})

	return result
}
