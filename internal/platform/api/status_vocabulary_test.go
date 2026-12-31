package api

import (
	"slices"
	"strings"
	"testing"

	"girdra.dev/girdra/internal/productivity"
)

func TestGitHubClosingDoesNotDependOnStatusNames(t *testing.T) {
	for name, names := range map[string][3]string{
		"English": {"In progress", "Done", "Closed"},
		"French":  {"En cours", "Terminé", "Fermé"},
		"custom":  {"Terminé", "Lune", "Mars"},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := closingFallbackFixture(t, "")
			list := fixture.organization.lists["dev"]
			list.Statuses = []productivity.ListStatus{
				{ID: "doing", Name: names[0], Group: productivity.StatusActive},
				{ID: "closed", Name: names[2], Group: productivity.StatusClosed},
				{ID: "done", Name: names[1], Group: productivity.StatusDone},
			}
			fixture.organization.lists["dev"] = list

			item := fixture.organization.items["bug"]
			item.Status = names[0]
			fixture.organization.items["bug"] = item

			if mapping := defaultGitHubIssueStatusMapping(list); mapping.Open != "doing" || mapping.Closed != "done" {
				t.Fatalf("issue mapping = %+v", mapping)
			}

			applyWebhook(t, fixture, "pull_request", closingPullRequestPayload("Closes HS-12"))

			if item = fixture.organization.items["bug"]; item.Status != names[1] || item.CompletedAt == nil {
				t.Fatalf("merged pull request left the item in %+v", item)
			}
		})
	}
}

func TestInstalledStatusesEndWithOneClosingColumn(t *testing.T) {
	for name, test := range map[string]struct{ names, want []string }{
		"no status":       {nil, []string{"Not started:active", "In progress:active", "Closed:closed"}},
		"built-in names":  {defaultStatusNames(), []string{"Not started:active", "In progress:active", "Closed:closed"}},
		"French type":     {[]string{"À faire", "Terminé"}, []string{"À faire:active", "Terminé:active", "Closed:closed"}},
		"already closing": {[]string{"Open", "closed"}, []string{"Open:active", "Closed:closed"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := []string{}
			for _, status := range installedStatuses(test.names) {
				got = append(got, status.Name+":"+string(status.Group))
			}

			if !slices.Equal(got, test.want) {
				t.Fatalf("statuses = %s", strings.Join(got, ", "))
			}
		})
	}
}
