package apps

import (
	"context"
	"errors"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

type memoryRepository struct {
	value UserPreferences
}

func (r *memoryRepository) GetPreferences(_ context.Context, userID string) (UserPreferences, error) {
	if r.value.UserID == "" {
		r.value = DefaultPreferences(userID)
	}

	return r.value, nil
}

func (r *memoryRepository) UpdatePreferences(
	_ context.Context,
	value UserPreferences,
	expectedVersion int64,
) (UserPreferences, error) {
	if r.value.UserID != "" && r.value.Version != expectedVersion {
		return UserPreferences{}, domain.ErrConflict
	}

	value.Version = expectedVersion + 1
	r.value = value

	return value, nil
}

func TestGetPreferencesDefaultsToNoPinnedApp(t *testing.T) {
	service := NewService(&memoryRepository{})

	value, err := service.GetPreferences(context.Background(), " Owner@Example.com ")
	if err != nil {
		t.Fatal(err)
	}

	if value.UserID != "owner@example.com" || value.Version != 1 || len(value.Pinned) != 0 ||
		len(value.Home.Widgets) != 2 || value.Home.Widgets[0] != "deadlines" {
		t.Fatalf("defaults = %+v", value)
	}
}

func TestUpdatePreferencesNormalizesAndAdvancesVersion(t *testing.T) {
	repository := &memoryRepository{}
	service := NewService(repository)

	updated, err := service.UpdatePreferences(context.Background(), UserPreferences{
		UserID: "Owner@example.com", Pinned: []string{" github ", "budgets"},
		Home: HomePreferences{Widgets: []string{"to-process", "deadlines"}},
	}, 1)
	if err != nil {
		t.Fatal(err)
	}

	if updated.Version != 2 || updated.UserID != "owner@example.com" ||
		len(updated.Pinned) != 2 || updated.Pinned[0] != "github" || updated.Pinned[1] != "budgets" ||
		updated.Home.Widgets[0] != "to-process" {
		t.Fatalf("updated = %+v", updated)
	}
}

func TestUpdatePreferencesRejectsInvalidHomeWidgets(t *testing.T) {
	service := NewService(&memoryRepository{})
	for name, widgets := range map[string][]string{
		"unknown":   {"deadlines", "other"},
		"duplicate": {"deadlines", "deadlines"},
		"too many":  {"deadlines", "to-process", "third"},
	} {
		_, err := service.UpdatePreferences(context.Background(), UserPreferences{
			UserID: "owner", Home: HomePreferences{Widgets: widgets},
		}, 1)
		if !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}

func TestUpdatePreferencesRejectsInvalidPins(t *testing.T) {
	service := NewService(&memoryRepository{})
	tooMany := make([]string, MaxPinned+1)

	for index := range tooMany {
		tooMany[index] = "app-" + string(rune('a'+index))
	}

	cases := map[string]UserPreferences{
		"duplicate": {UserID: "owner", Pinned: []string{"github", "github"}},
		"not slug":  {UserID: "owner", Pinned: []string{"GitHub App"}},
		"empty":     {UserID: "owner", Pinned: []string{""}},
		"no user":   {Pinned: []string{"github"}},
		"too many":  {UserID: "owner", Pinned: tooMany},
	}
	for name, value := range cases {
		if _, err := service.UpdatePreferences(context.Background(), value, 1); !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("%s: error = %v, want ErrInvalid", name, err)
		}
	}

	if _, err := service.UpdatePreferences(context.Background(), UserPreferences{UserID: "owner"}, 0); !errors.Is(
		err, domain.ErrInvalid,
	) {
		t.Fatalf("version 0 must be rejected, got %v", err)
	}
}

func TestUpdatePreferencesNormalizesGitHubChoices(t *testing.T) {
	service := NewService(&memoryRepository{})

	updated, err := service.UpdatePreferences(context.Background(), UserPreferences{
		UserID: "owner",
		GitHub: GitHubPreferences{
			PullRequestFilters: GitHubPullRequestFilters{
				Repository: " Acme/girdra ",
				State:      "closed",
				Review:     "approved",
			},
			PinnedWorkflows: []PinnedWorkflow{
				{ListID: " dev ", Repository: "Acme/Girdra", WorkflowID: 7, WorkflowName: " CI "},
				{ListID: "dev", Repository: "acme/other", WorkflowID: 8},
			},
		},
	}, 1)
	if err != nil {
		t.Fatal(err)
	}

	pins := updated.GitHub.PinnedWorkflows
	if updated.GitHub.PullRequestFilters.Repository != "Acme/girdra" || len(pins) != 2 ||
		pins[0].ListID != "dev" || pins[0].Repository != "acme/girdra" || pins[0].WorkflowName != "CI" {
		t.Fatalf("github = %+v", updated.GitHub)
	}
}

func TestUpdatePreferencesRejectsInvalidGitHubChoices(t *testing.T) {
	service := NewService(&memoryRepository{})

	for name, github := range map[string]GitHubPreferences{
		"state":      {PullRequestFilters: GitHubPullRequestFilters{State: "merged"}},
		"review":     {PullRequestFilters: GitHubPullRequestFilters{Review: "maybe"}},
		"checks":     {PullRequestFilters: GitHubPullRequestFilters{Checks: "red"}},
		"no list":    {PinnedWorkflows: []PinnedWorkflow{{Repository: "a/b", WorkflowID: 1}}},
		"repository": {PinnedWorkflows: []PinnedWorkflow{{ListID: "l", Repository: "ab", WorkflowID: 1}}},
		"workflow":   {PinnedWorkflows: []PinnedWorkflow{{ListID: "l", Repository: "a/b"}}},
		"duplicate": {PinnedWorkflows: []PinnedWorkflow{
			{ListID: "l", Repository: "a/b", WorkflowID: 1}, {ListID: "l", Repository: "A/B", WorkflowID: 2},
		}},
	} {
		_, err := service.UpdatePreferences(context.Background(), UserPreferences{UserID: "owner", GitHub: github}, 1)
		if !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}
