package api

import (
	"testing"

	"girdra.dev/girdra/internal/productivity"
)

func TestDefaultGitHubIssueStatusMappingUsesWorkflowGroups(t *testing.T) {
	list := productivity.OrganizationList{Statuses: []productivity.ListStatus{
		{ID: "todo", Name: "À faire", Group: productivity.StatusActive},
		{ID: "doing", Name: "En cours", Group: productivity.StatusActive},
		{ID: "done", Name: "Terminé", Group: productivity.StatusDone},
	}}

	mapping := defaultGitHubIssueStatusMapping(list)
	if mapping.Open != "todo" || mapping.Closed != "done" {
		t.Fatalf("default mapping = %#v", mapping)
	}

	if status, err := resolveGitHubIssueStatus(list, mapping, "open"); err != nil || status != "À faire" {
		t.Fatalf("open status = %q, %v", status, err)
	}

	if status, err := resolveGitHubIssueStatus(list, mapping, "closed"); err != nil || status != "Terminé" {
		t.Fatalf("closed status = %q, %v", status, err)
	}
}

func TestGitHubIssueStatusMappingRejectsObsoleteStatusIDs(t *testing.T) {
	list := productivity.OrganizationList{Statuses: []productivity.ListStatus{
		{ID: "active", Name: "En cours", Group: productivity.StatusActive},
		{ID: "closed", Name: "Clôturé", Group: productivity.StatusClosed},
	}}

	_, err := normalizeAndValidateGitHubStatusMapping(list, githubIssueStatusMapping{
		Open: "removed-status", Closed: "closed",
	}, true)
	if err == nil {
		t.Fatal("obsolete status ID was accepted")
	}
}

func TestGitHubIssueStatusMappingDefaultsOnlyWhenEntirelyAbsent(t *testing.T) {
	list := productivity.OrganizationList{Statuses: []productivity.ListStatus{
		{ID: "active", Name: "En cours", Group: productivity.StatusActive},
		{ID: "closed", Name: "Clôturé", Group: productivity.StatusClosed},
	}}

	defaulted, err := normalizeAndValidateGitHubStatusMapping(list, githubIssueStatusMapping{}, false)
	if err != nil || defaulted.Open != "active" || defaulted.Closed != "closed" {
		t.Fatalf("absent mapping default = %#v, %v", defaulted, err)
	}

	_, err = normalizeAndValidateGitHubStatusMapping(list, githubIssueStatusMapping{Open: "active"}, true)
	if err == nil {
		t.Fatal("partial status mapping was accepted")
	}

	_, err = normalizeAndValidateGitHubStatusMapping(list, githubIssueStatusMapping{}, true)
	if err == nil {
		t.Fatal("explicitly empty status mapping was replaced with defaults")
	}
}

func TestGitHubStatusMappingKeysNormalizeRepositoryCase(t *testing.T) {
	input := map[string]githubIssueStatusMapping{
		"Acme/Girdra": {Open: "active", Closed: "closed"},
	}

	normalized, err := normalizeGitHubStatusMappingKeys(input)
	if err != nil {
		t.Fatal(err)
	}

	if normalized["acme/girdra"] != input["Acme/Girdra"] {
		t.Fatalf("normalized status mapping = %#v", normalized)
	}

	_, err = normalizeGitHubStatusMappingKeys(map[string]githubIssueStatusMapping{
		"Acme/Girdra": {Open: "active", Closed: "closed"},
		"acme/girdra": {Open: "other", Closed: "closed"},
	})
	if err == nil {
		t.Fatal("duplicate case-normalized repository keys were accepted")
	}
}

func TestGitHubListMappingKeysNormalizeAndRejectDuplicates(t *testing.T) {
	got, err := normalizeGitHubListMappingKeys(map[string]string{"Acme/Girdra": "dev"})
	if err != nil || got["acme/girdra"] != "dev" {
		t.Fatalf("normalized list mapping = %v, err=%v", got, err)
	}

	_, err = normalizeGitHubListMappingKeys(map[string]string{
		"Acme/Girdra": "first",
		"acme/girdra": "second",
	})
	if err == nil {
		t.Fatal("duplicate case-normalized repository keys were accepted")
	}
}
