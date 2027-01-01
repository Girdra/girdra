package mongo

import (
	"testing"

	"go.girdra.dev/girdra/internal/apps"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestAppPreferencesRequireUniqueOwnerIndex(t *testing.T) {
	indexes := appPreferencesIndexes()
	if len(indexes) != 1 || indexes[0].Options == nil {
		t.Fatalf("app preferences must have one unique owner index: %#v", indexes)
	}

	opts := &options.IndexOptions{}
	for _, apply := range indexes[0].Options.List() {
		if err := apply(opts); err != nil {
			t.Fatal(err)
		}
	}

	if opts.Unique == nil || !*opts.Unique {
		t.Fatalf("owner index is not unique: %#v", opts.Unique)
	}
}

func TestAppPreferencesMongoDTOPreservesOrderAndVersion(t *testing.T) {
	want := apps.UserPreferences{
		UserID: "owner@example.com", Version: 4, Pinned: []string{"github", "budgets"},
		Home: apps.HomePreferences{Widgets: []string{"to-process", "deadlines"}},
	}

	raw, err := bson.Marshal(appPreferencesToDTO(want))
	if err != nil {
		t.Fatal(err)
	}

	var got appPreferencesDTO
	if err := bson.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	actual := appPreferencesFromDTO(got)
	if actual.UserID != want.UserID || actual.Version != want.Version ||
		len(actual.Pinned) != 2 || actual.Pinned[0] != "github" || actual.Pinned[1] != "budgets" ||
		len(actual.Home.Widgets) != 2 || actual.Home.Widgets[0] != "to-process" {
		t.Fatalf("round trip = %+v, want %+v", actual, want)
	}

	if empty := appPreferencesFromDTO(appPreferencesDTO{UserID: "owner"}); empty.Pinned == nil {
		t.Fatal("a missing pin list must decode as an empty list")
	}

	if empty := appPreferencesFromDTO(appPreferencesDTO{UserID: "owner"}); len(empty.Home.Widgets) != 2 {
		t.Fatalf("legacy document home defaults = %+v", empty.Home)
	}
}

func TestAppPreferencesMongoDTOKeepsGitHubChoices(t *testing.T) {
	want := apps.UserPreferences{
		UserID: "owner", Version: 2, Pinned: []string{},
		GitHub: apps.GitHubPreferences{
			PullRequestFilters: apps.GitHubPullRequestFilters{WorkspaceID: "projets", State: "open", Checks: "failure"},
			PinnedWorkflows: []apps.PinnedWorkflow{
				{ListID: "dev", Repository: "a/b", WorkflowID: 3, WorkflowName: "CI"},
			},
		},
	}

	actual := appPreferencesFromDTO(appPreferencesToDTO(want))
	if actual.GitHub.PullRequestFilters != want.GitHub.PullRequestFilters ||
		len(actual.GitHub.PinnedWorkflows) != 1 || actual.GitHub.PinnedWorkflows[0] != want.GitHub.PinnedWorkflows[0] {
		t.Fatalf("github = %+v", actual.GitHub)
	}

	legacy := appPreferencesFromDTO(appPreferencesDTO{UserID: "owner", Version: 1})
	if legacy.GitHub.PinnedWorkflows == nil || legacy.GitHub.PullRequestFilters != (apps.GitHubPullRequestFilters{}) {
		t.Fatalf("legacy document = %+v", legacy.GitHub)
	}
}
