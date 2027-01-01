package api

import (
	"context"

	"go.girdra.dev/girdra/internal/apps"
	"go.girdra.dev/girdra/internal/domain"
)

// ConfigureApps wires the per-user preferences of the "Apps" menu (pinned apps).
func ConfigureApps(h *Handler, service *apps.Service) { h.apps = service }

// appPreferencesInput replaces the parts it carries: a client that only
// knows the pins (or only the GitHub choices) leaves the other part as is.
type appPreferencesInput struct {
	Body struct {
		Version int64                     `json:"version"`
		Pinned  []string                  `json:"pinned,omitempty" maxItems:"12" required:"false"`
		GitHub  *githubAppPreferencesBody `json:"github,omitempty"                 required:"false"`
		Home    *homeAppPreferencesBody   `json:"home,omitempty"                   required:"false"`
	}
}

type githubPullRequestFiltersBody struct {
	WorkspaceID string `json:"workspaceId" maxLength:"200" required:"false"`
	Repository  string `json:"repository"  maxLength:"200" required:"false"`
	State       string `json:"state"                       required:"false" enum:",open,closed"`
	Author      string `json:"author"      maxLength:"200" required:"false"`
	Review      string `json:"review"                      required:"false" enum:",approved,changes_requested,pending"`
	Checks      string `json:"checks"                      required:"false" enum:",success,failure,pending"`
}

type pinnedWorkflowBody struct {
	ListID       string `json:"listId"       maxLength:"200"`
	Repository   string `json:"repository"   maxLength:"200"`
	WorkflowID   int64  `json:"workflowId"                   minimum:"1"`
	WorkflowName string `json:"workflowName" maxLength:"200"             required:"false"`
}

type githubAppPreferencesBody struct {
	PullRequestFilters githubPullRequestFiltersBody `json:"pullRequestFilters"`
	PinnedWorkflows    []pinnedWorkflowBody         `json:"pinnedWorkflows"    maxItems:"200"`
}

type homeAppPreferencesBody struct {
	Widgets []string `json:"widgets" maxItems:"2"`
}

type (
	appPreferencesOutput struct{ Body appPreferencesBody }
	appPreferencesBody   struct {
		Version int64                    `json:"version"`
		Pinned  []string                 `json:"pinned"`
		GitHub  githubAppPreferencesBody `json:"github"`
		Home    homeAppPreferencesBody   `json:"home"`
	}
)

func githubPreferencesBody(value apps.GitHubPreferences) githubAppPreferencesBody {
	filters := value.PullRequestFilters
	pins := make([]pinnedWorkflowBody, 0, len(value.PinnedWorkflows))

	for _, pin := range value.PinnedWorkflows {
		pins = append(pins, pinnedWorkflowBody{
			ListID: pin.ListID, Repository: pin.Repository, WorkflowID: pin.WorkflowID, WorkflowName: pin.WorkflowName,
		})
	}

	return githubAppPreferencesBody{
		PullRequestFilters: githubPullRequestFiltersBody{
			WorkspaceID: filters.WorkspaceID, Repository: filters.Repository, State: filters.State,
			Author: filters.Author, Review: filters.Review, Checks: filters.Checks,
		},
		PinnedWorkflows: pins,
	}
}

func githubPreferencesFromBody(value githubAppPreferencesBody) apps.GitHubPreferences {
	filters := value.PullRequestFilters
	pins := make([]apps.PinnedWorkflow, 0, len(value.PinnedWorkflows))

	for _, pin := range value.PinnedWorkflows {
		pins = append(pins, apps.PinnedWorkflow{
			ListID: pin.ListID, Repository: pin.Repository, WorkflowID: pin.WorkflowID, WorkflowName: pin.WorkflowName,
		})
	}

	return apps.GitHubPreferences{
		PullRequestFilters: apps.GitHubPullRequestFilters{
			WorkspaceID: filters.WorkspaceID, Repository: filters.Repository, State: filters.State,
			Author: filters.Author, Review: filters.Review, Checks: filters.Checks,
		},
		PinnedWorkflows: pins,
	}
}

func appPreferencesResponse(value apps.UserPreferences) *appPreferencesOutput {
	pinned := value.Pinned
	if pinned == nil {
		pinned = []string{}
	}

	return &appPreferencesOutput{Body: appPreferencesBody{
		Version: value.Version, Pinned: pinned, GitHub: githubPreferencesBody(value.GitHub),
		Home: homeAppPreferencesBody{Widgets: value.Home.Widgets},
	}}
}

func (h *Handler) getAppPreferences(ctx context.Context, _ *struct{}) (*appPreferencesOutput, error) {
	if h.apps == nil {
		return nil, problem(domain.ErrNotFound)
	}

	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	value, err := h.apps.GetPreferences(ctx, userID)
	if err != nil {
		return nil, problem(err)
	}

	return appPreferencesResponse(value), nil
}

func (h *Handler) updateAppPreferences(
	ctx context.Context,
	input *appPreferencesInput,
) (*appPreferencesOutput, error) {
	if h.apps == nil {
		return nil, problem(domain.ErrNotFound)
	}

	userID, err := h.currentActorID(ctx)
	if err != nil {
		return nil, err
	}

	current, err := h.apps.GetPreferences(ctx, userID)
	if err != nil {
		return nil, problem(err)
	}

	next := apps.UserPreferences{UserID: userID, Pinned: current.Pinned, GitHub: current.GitHub, Home: current.Home}
	if input.Body.Pinned != nil {
		next.Pinned = input.Body.Pinned
	}

	if input.Body.GitHub != nil {
		next.GitHub = githubPreferencesFromBody(*input.Body.GitHub)
	}

	if input.Body.Home != nil {
		next.Home = apps.HomePreferences{Widgets: input.Body.Home.Widgets}
	}

	value, err := h.apps.UpdatePreferences(ctx, next, input.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return appPreferencesResponse(value), nil
}
