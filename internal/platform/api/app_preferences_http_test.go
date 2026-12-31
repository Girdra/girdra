package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"girdra.dev/girdra/internal/apps"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/platform/config"
	"girdra.dev/girdra/internal/settings"
)

type memoryAppPreferences struct {
	values map[string]apps.UserPreferences
}

func (r *memoryAppPreferences) GetPreferences(_ context.Context, userID string) (apps.UserPreferences, error) {
	value, ok := r.values[userID]
	if !ok {
		value = apps.DefaultPreferences(userID)
		r.values[userID] = value
	}

	return value, nil
}

func (r *memoryAppPreferences) UpdatePreferences(
	ctx context.Context,
	value apps.UserPreferences,
	expectedVersion int64,
) (apps.UserPreferences, error) {
	current, _ := r.GetPreferences(ctx, value.UserID)
	if current.Version != expectedVersion {
		return apps.UserPreferences{}, domain.ErrConflict
	}

	value.Version = expectedVersion + 1
	r.values[value.UserID] = value

	return value, nil
}

func putAppPreferences(t *testing.T, url, body string) *http.Response {
	t.Helper()

	request, err := http.NewRequest(http.MethodPut, url+"/api/v1/apps/preferences", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	return response
}

func TestAppPreferencesHTTPPinsAppsWithOptimisticVersion(t *testing.T) {
	repository := &memoryAppPreferences{values: map[string]apps.UserPreferences{}}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled:  true,
			SessionSecret: "a secret long enough for secure session cookies",
			Version:       1,
			UpdatedAt:     fixedClock{}.Now(),
		}},
		func(h *Handler) { ConfigureApps(h, apps.NewService(repository)) },
	)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/v1/apps/preferences")
	if err != nil {
		t.Fatal(err)
	}

	var initial appPreferencesBody
	if err := json.NewDecoder(response.Body).Decode(&initial); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if response.StatusCode != http.StatusOK || initial.Version != 1 || initial.Pinned == nil ||
		len(initial.Pinned) != 0 {
		t.Fatalf("initial preferences = %d %+v", response.StatusCode, initial)
	}

	response = putAppPreferences(t, server.URL, `{"version":1,"pinned":["github"]}`)

	var updated appPreferencesBody
	if err := json.NewDecoder(response.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if response.StatusCode != http.StatusOK || updated.Version != 2 || len(updated.Pinned) != 1 ||
		updated.Pinned[0] != "github" {
		t.Fatalf("updated preferences = %d %+v", response.StatusCode, updated)
	}

	response = putAppPreferences(t, server.URL, `{"version":1,"pinned":[]}`)
	_ = response.Body.Close()

	if response.StatusCode != http.StatusConflict {
		t.Fatalf("stale version status = %d, want 409", response.StatusCode)
	}

	response = putAppPreferences(t, server.URL, `{"version":2,"pinned":["github","github"]}`)
	_ = response.Body.Close()

	if response.StatusCode != http.StatusBadRequest && response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate pin status = %d, want 400/422", response.StatusCode)
	}
}

func TestAppPreferencesHTTPKeepsGitHubChoicesApartFromPins(t *testing.T) {
	repository := &memoryAppPreferences{values: map[string]apps.UserPreferences{}}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled:  true,
			SessionSecret: "a secret long enough for secure session cookies",
			Version:       1,
			UpdatedAt:     fixedClock{}.Now(),
		}},
		func(h *Handler) { ConfigureApps(h, apps.NewService(repository)) },
	)
	defer server.Close()

	decode := func(response *http.Response) appPreferencesBody {
		t.Helper()

		defer func() { _ = response.Body.Close() }()

		var value appPreferencesBody
		if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
			t.Fatal(err)
		}

		if response.StatusCode != http.StatusOK {
			t.Fatalf("status = %d %+v", response.StatusCode, value)
		}

		return value
	}

	updated := decode(putAppPreferences(t, server.URL, `{"version":1,"github":{
		"pullRequestFilters":{"workspaceId":"projets","repository":"Acme/girdra","state":"open","author":"acme","review":"","checks":"failure"},
		"pinnedWorkflows":[{"listId":"dev","repository":"Acme/Girdra","workflowId":42,"workflowName":"CI"}]}}`))

	filters := updated.GitHub.PullRequestFilters
	if updated.Version != 2 || filters.WorkspaceID != "projets" || filters.State != "open" ||
		filters.Checks != "failure" ||
		len(updated.GitHub.PinnedWorkflows) != 1 ||
		updated.GitHub.PinnedWorkflows[0].Repository != "acme/girdra" {
		t.Fatalf("github preferences = %+v", updated)
	}

	home := decode(putAppPreferences(t, server.URL, `{"version":2,"home":{"widgets":["to-process","deadlines"]}}`))
	if home.Version != 3 || len(home.Home.Widgets) != 2 || home.Home.Widgets[0] != "to-process" {
		t.Fatalf("home preferences = %+v", home.Home)
	}

	// Un client qui n'envoie que les apps épinglées ne perd ni GitHub ni l'accueil.
	pinned := decode(putAppPreferences(t, server.URL, `{"version":3,"pinned":["github"]}`))
	if len(pinned.Pinned) != 1 || pinned.GitHub.PullRequestFilters.State != "open" ||
		len(pinned.GitHub.PinnedWorkflows) != 1 || pinned.Home.Widgets[0] != "to-process" {
		t.Fatalf("pins kept github = %+v", pinned)
	}

	for name, body := range map[string]string{
		"unknown state": `{"version":4,"github":{"pullRequestFilters":{"state":"merged"},"pinnedWorkflows":[]}}`,
		"workflow id":   `{"version":4,"github":{"pullRequestFilters":{},"pinnedWorkflows":[{"listId":"dev","repository":"a/b","workflowId":0}]}}`,
		"duplicate pin": `{"version":4,"github":{"pullRequestFilters":{},"pinnedWorkflows":[{"listId":"dev","repository":"a/b","workflowId":1},{"listId":"dev","repository":"A/B","workflowId":2}]}}`,
	} {
		response := putAppPreferences(t, server.URL, body)
		_ = response.Body.Close()

		if response.StatusCode != http.StatusBadRequest && response.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("%s status = %d, want 400/422", name, response.StatusCode)
		}
	}
}
