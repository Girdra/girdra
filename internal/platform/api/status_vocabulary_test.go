package api

// French status labels are intentional: GitHub closing rules must use status groups, not displayed names.

import (
	"testing"

	"go.girdra.dev/girdra/internal/productivity"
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
