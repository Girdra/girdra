package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/productivity"
)

const mergedPullRequestReferencingItems = `{"action":"closed","repository":{"full_name":"Acme/girdra"},"pull_request":{"number":9,"node_id":"PR_9","title":"fix(listes): champs","body":"Closes HS-12.\n\nSans lien avec HS-13.","html_url":"https://github.com/Acme/girdra/pull/9","state":"closed","merged":true,"merged_at":"2026-11-26T12:00:00Z","user":{"login":"Acme"},"base":{"ref":"main"},"head":{"ref":"fix","sha":"def"},"created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T12:00:00Z"}}`

func referencedItemsFixture(t *testing.T) githubSyncFixture {
	t.Helper()

	gitHub := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(gitHub.Close)

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)

	for _, item := range []productivity.Item{
		{ID: "bug", PublicID: "HS-12", Title: "Bug", Status: "En cours"},
		{ID: "other", PublicID: "HS-13", Title: "Other", Status: "Not started"},
	} {
		item.ListID, item.OwnerID, item.Type, item.Version = "dev", "development@local", "task", 1
		fixture.organization.items[item.ID] = item
	}

	return fixture
}

func TestMergedPullRequestReferencesDoNotChangeItemStatuses(t *testing.T) {
	fixture := referencedItemsFixture(t)

	applyWebhook(
		t,
		fixture,
		"pull_request",
		strings.ReplaceAll(mergedPullRequestReferencingItems, "Closes HS-12", "Fixes HS-12"),
	)

	if item := fixture.organization.items["bug"]; item.Status != "En cours" || item.CompletedAt != nil {
		t.Fatalf("closing keyword changed item status: %+v", item)
	}

	if item := fixture.organization.items["other"]; item.Status != "Not started" {
		t.Fatalf("mentioned item = %+v", item)
	}
}

func TestOpenPullRequestDoesNotCloseItsItems(t *testing.T) {
	fixture := referencedItemsFixture(t)

	applyWebhook(
		t,
		fixture,
		"pull_request",
		`{"action":"opened","repository":{"full_name":"Acme/girdra"},"pull_request":{"number":9,"node_id":"PR_9","title":"Closes HS-12","html_url":"https://github.com/Acme/girdra/pull/9","state":"open","user":{"login":"Acme"},"base":{"ref":"main"},"head":{"ref":"fix","sha":"def"},"created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T10:00:00Z"}}`,
	)

	if item := fixture.organization.items["bug"]; item.Status != "En cours" {
		t.Fatalf("item = %+v", item)
	}
}

func TestClosedUnmergedPullRequestDoesNotCloseItsItems(t *testing.T) {
	fixture := referencedItemsFixture(t)

	applyWebhook(
		t,
		fixture,
		"pull_request",
		`{"action":"closed","repository":{"full_name":"Acme/girdra"},"pull_request":{"number":10,"node_id":"PR_10","title":"Closes HS-12","html_url":"https://github.com/Acme/girdra/pull/10","state":"closed","merged":false,"user":{"login":"Acme"},"base":{"ref":"main"},"head":{"ref":"fix","sha":"ghi"},"created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T11:00:00Z"}}`,
	)

	if item := fixture.organization.items["bug"]; item.Status != "En cours" || item.CompletedAt != nil {
		t.Fatalf("item after closing without a merge = %+v", item)
	}
}

func closingFallbackFixture(t *testing.T, targetID string) githubSyncFixture {
	t.Helper()

	fixture := referencedItemsFixture(t)
	list := fixture.organization.lists["dev"]
	list.Statuses = []productivity.ListStatus{
		{ID: "doing", Name: "En cours", Group: productivity.StatusActive},
		{ID: "testing", Name: "A tester", Group: productivity.StatusActive},
		{ID: "done", Name: "Closed", Group: productivity.StatusDone},
		{ID: "archived", Name: "Archived", Group: productivity.StatusClosed},
	}
	list.PullRequestClosingStatusID = targetID
	fixture.organization.lists["dev"] = list

	item := fixture.organization.items["bug"]
	item.Status = "En cours"
	fixture.organization.items["bug"] = item

	return fixture
}

func closingPullRequestPayload(reference string) string {
	return `{"action":"closed","repository":{"full_name":"Acme/girdra"},"pull_request":{"number":9,"node_id":"PR_9","title":"` +
		reference + `","html_url":"https://github.com/Acme/girdra/pull/9","state":"closed","merged":true,"merged_at":"2026-11-26T12:00:00Z","user":{"login":"Acme"},"base":{"ref":"main"},"head":{"ref":"fix","sha":"def"},"created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T12:00:00Z"}}`
}

func TestMergedClosesUsesExplicitLegacyTarget(t *testing.T) {
	fixture := closingFallbackFixture(t, "testing")

	applyWebhook(t, fixture, "pull_request", closingPullRequestPayload("Closes HS-12"))

	item := fixture.organization.items["bug"]
	if item.Status != "A tester" || item.CompletedAt != nil {
		t.Fatalf("explicit active closing target = %+v", item)
	}
}

func TestMergedClosesProcessesMultipleItemsWhenProjectionAlreadyMerged(t *testing.T) {
	fixture := closingFallbackFixture(t, "testing")
	fixture.organization.items["other"] = productivity.Item{
		ID: "other", PublicID: "HS-13", ListID: "dev", OwnerID: "development@local",
		Type: "task", Title: "Other", Status: "En cours", Version: 1,
	}
	fixture.pulls.values["already-merged"] = github.PullRequest{
		OwnerID: "development@local", WorkspaceID: "projets", Repository: "acme/girdra",
		Number: 9, Merged: true, UpdatedAt: time.Date(2026, time.November, 26, 12, 1, 0, 0, time.UTC),
	}

	applyWebhook(t, fixture, "pull_request", closingPullRequestPayload("Closes HS-12\\nCloses HS-13"))

	for _, id := range []string{"bug", "other"} {
		if item := fixture.organization.items[id]; item.Status != "A tester" || item.CompletedAt != nil {
			t.Fatalf("item %s was not transitioned to the configured active status: %+v", id, item)
		}
	}

	for _, stored := range fixture.pulls.values {
		if stored.Number == 9 && !stored.UpdatedAt.After(time.Date(2026, time.November, 26, 12, 0, 0, 0, time.UTC)) {
			t.Fatalf("stale webhook regressed the Pull Request projection: %+v", stored)
		}
	}
}

func TestMergedClosesWithEmptyLegacyTargetUsesHistoricalCompletedDefault(t *testing.T) {
	fixture := closingFallbackFixture(t, "")

	applyWebhook(t, fixture, "pull_request", closingPullRequestPayload("Closes HS-12"))

	item := fixture.organization.items["bug"]
	if item.Status != "Closed" || item.CompletedAt == nil ||
		!item.CompletedAt.Equal(time.Date(2026, time.November, 26, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("empty legacy target did not use historical default/completion: %+v", item)
	}
}

func TestMergedClosesDoesNotFallbackWhenWorkflowRuleIsConfigured(t *testing.T) {
	fixture := closingFallbackFixture(t, "testing")
	fixture.connectors.values[0].Config[githubRepositoryWorkflowStatusMappingsConfigKey] = `{"acme/girdra":[{"workflowIds":[],"sourceStatusIds":[],"targetStatusId":"missing"}]}`

	applyWebhook(t, fixture, "pull_request", closingPullRequestPayload("Closes HS-12"))

	if item := fixture.organization.items["bug"]; item.Status != "En cours" || item.CompletedAt != nil {
		t.Fatalf("configured workflow rule fell back to legacy target: %+v", item)
	}
}

func TestMergedClosesDoesNotReplacePausedWorkflowRule(t *testing.T) {
	fixture := closingFallbackFixture(t, "testing")
	fixture.connectors.values[0].Config[githubRepositoryWorkflowStatusMappingsConfigKey] = `{"acme/girdra":[{"workflowIds":[10],"sourceStatusIds":["doing"],"targetStatusId":"done","paused":true}]}`

	applyWebhook(t, fixture, "pull_request", closingPullRequestPayload("Closes HS-12"))

	if item := fixture.organization.items["bug"]; item.Status != "En cours" || item.CompletedAt != nil {
		t.Fatalf("pausing a rule started the closing on merge: %+v", item)
	}
}

func TestMergedNonClosesReferencesDoNotUseLegacyFallback(t *testing.T) {
	for _, reference := range []string{"Fixes HS-12", "Resolves HS-12", "Girdra-Items: HS-12"} {
		t.Run(reference, func(t *testing.T) {
			fixture := closingFallbackFixture(t, "done")

			applyWebhook(t, fixture, "pull_request", closingPullRequestPayload(reference))

			if item := fixture.organization.items["bug"]; item.Status != "En cours" || item.CompletedAt != nil {
				t.Fatalf("%q triggered legacy fallback: %+v", reference, item)
			}
		})
	}
}

func TestItemPullRequestsAndPublicIDHTTP(t *testing.T) {
	fixture := referencedItemsFixture(t)
	applyWebhook(t, fixture, "pull_request", mergedPullRequestReferencingItems)

	var pulls []itemPullRequestDTO
	getJSON(t, fixture.server.URL+"/api/v1/items/bug/pull-requests", &pulls)

	if len(pulls) != 1 || pulls[0].Number != 9 || !pulls[0].Closing || !pulls[0].Merged ||
		pulls[0].URL != "https://github.com/Acme/girdra/pull/9" {
		t.Fatalf("pulls of HS-12 = %+v", pulls)
	}

	getJSON(t, fixture.server.URL+"/api/v1/items/other/pull-requests", &pulls)

	if len(pulls) != 1 || pulls[0].Closing {
		t.Fatalf("pulls of HS-13 = %+v", pulls)
	}

	var item struct {
		ID     string `json:"id"`
		ListID string `json:"listId"`
	}
	getJSON(t, fixture.server.URL+"/api/v1/items/by-public-id/hs-12", &item)

	if item.ID != "bug" || item.ListID != "dev" {
		t.Fatalf("item = %+v", item)
	}

	response, err := http.Get(fixture.server.URL + "/api/v1/items/by-public-id/HS-99")
	if err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown HS status = %d", response.StatusCode)
	}
}

func TestBatchItemPullRequestsHTTPUsesOneOwnerScopedProjection(t *testing.T) {
	fixture := referencedItemsFixture(t)
	applyWebhook(t, fixture, "pull_request", mergedPullRequestReferencingItems)

	response, err := http.Post(
		fixture.server.URL+"/api/v1/items/pull-requests/batch",
		"application/json",
		strings.NewReader(`{"listId":"dev","publicIds":["HS-12","HS-13","HS-99"]}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("batch status = %d", response.StatusCode)
	}

	var result []itemPullRequestsBatchResult
	if err = json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}

	if len(result) != 3 || result[0].PublicID != "HS-12" || len(result[0].PullRequests) != 1 ||
		!result[0].PullRequests[0].Closing || result[1].PublicID != "HS-13" ||
		len(result[1].PullRequests) != 1 || result[1].PullRequests[0].Closing ||
		result[2].PublicID != "HS-99" || len(result[2].PullRequests) != 0 {
		t.Fatalf("batch pull-request badges = %+v", result)
	}
}

func TestPublicIDHTTPResolvesOtherPrefixAndGitHubReferences(t *testing.T) {
	fixture := referencedItemsFixture(t)
	item := fixture.organization.items["bug"]
	item.PublicID = "JWT-12"
	fixture.organization.items["bug"] = item

	var resolved struct {
		ID       string `json:"id"`
		PublicID string `json:"publicId"`
	}
	getJSON(t, fixture.server.URL+"/api/v1/items/by-public-id/jwt-12", &resolved)

	if resolved.ID != "bug" || resolved.PublicID != "JWT-12" {
		t.Fatalf("resolved item = %+v", resolved)
	}

	payload := strings.ReplaceAll(mergedPullRequestReferencingItems, "Closes HS-12", "Closes JWT-12")
	applyWebhook(t, fixture, "pull_request", payload)

	var pulls []itemPullRequestDTO
	getJSON(t, fixture.server.URL+"/api/v1/items/bug/pull-requests", &pulls)

	if len(pulls) != 1 || !pulls[0].Closing {
		t.Fatalf("JWT pull requests = %+v", pulls)
	}
}

func TestBatchItemPullRequestsIgnoresMergedPRsFromBeforeItemCreation(t *testing.T) {
	fixture := referencedItemsFixture(t)
	item := fixture.organization.items["bug"]
	item.CreatedAt = time.Date(2026, 11, 29, 16, 0, 0, 0, time.UTC)
	fixture.organization.items["bug"] = item
	applyWebhook(t, fixture, "pull_request", mergedPullRequestReferencingItems)

	found := false

	for key, pull := range fixture.pulls.values {
		if pull.Number == 9 {
			pull.UpdatedAt = item.CreatedAt.Add(time.Hour)
			fixture.pulls.values[key] = pull
			found = true
		}
	}

	if !found {
		t.Fatal("fusion du PR de fixture absente")
	}

	response, err := http.Post(
		fixture.server.URL+"/api/v1/items/pull-requests/batch",
		"application/json",
		strings.NewReader(`{"listId":"dev","publicIds":["HS-12"]}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("batch status = %d", response.StatusCode)
	}

	var result []itemPullRequestsBatchResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}

	if len(result) != 1 || result[0].PublicID != "HS-12" || len(result[0].PullRequests) != 0 {
		t.Fatalf("old pull request linked to the new item: %+v", result)
	}
}

func getJSON(t *testing.T, url string, target any) {
	t.Helper()

	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d", url, response.StatusCode)
	}

	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatal(err)
	}
}

func mergeRuleFixture(t *testing.T, rule string) githubSyncFixture {
	t.Helper()

	fixture := closingFallbackFixture(t, "testing")
	fixture.organization.comments = map[string]productivity.ItemComment{}
	fixture.connectors.values[0].Config[githubRepositoryWorkflowStatusMappingsConfigKey] =
		`{"acme/girdra":[` + rule + `]}`

	return fixture
}

func TestMergedPullRequestMovesItemsWithAMergeRule(t *testing.T) {
	fixture := mergeRuleFixture(
		t,
		`{"onMerge":true,"branch":"main","sourceStatusIds":["doing"],"targetStatusId":"done"}`,
	)

	// Even a reference that does not close an item triggers the rule.
	applyWebhook(t, fixture, "pull_request", closingPullRequestPayload("Fixes HS-12"))

	item := fixture.organization.items["bug"]
	if item.Status != "Closed" {
		t.Fatalf("merge rule did not move the item: %+v", item)
	}

	if item.CompletedAt == nil || !item.CompletedAt.Equal(time.Date(2026, time.November, 26, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("merge rule did not complete the item at the merge date: %+v", item)
	}
}

func TestMergeRuleUsesTheTargetBranchOfThePullRequest(t *testing.T) {
	fixture := mergeRuleFixture(
		t,
		`{"onMerge":true,"branch":"release","sourceStatusIds":["doing"],"targetStatusId":"done"}`,
	)

	applyWebhook(t, fixture, "pull_request", closingPullRequestPayload("Fixes HS-12"))

	if item := fixture.organization.items["bug"]; item.Status != "En cours" {
		t.Fatalf("a rule of another branch moved the item: %+v", item)
	}
}

func TestPausedMergeRuleMovesNothing(t *testing.T) {
	fixture := mergeRuleFixture(t, `{"onMerge":true,"sourceStatusIds":["doing"],"targetStatusId":"done","paused":true}`)

	applyWebhook(t, fixture, "pull_request", closingPullRequestPayload("Fixes HS-12"))

	if item := fixture.organization.items["bug"]; item.Status != "En cours" {
		t.Fatalf("a paused rule moved the item: %+v", item)
	}
}

func TestMergeRuleRefusesNoWorkflowWithoutTheMergeTrigger(t *testing.T) {
	list := productivity.OrganizationList{}
	rule := githubWorkflowStatusRule{SourceStatusIDs: []string{"a"}, TargetStatusID: "b"}

	if err := validateGitHubWorkflowStatusRules(
		list,
		github.ActionWorkflows{},
		[]githubWorkflowStatusRule{rule},
	); err == nil {
		t.Fatal("a rule with neither workflow nor merge trigger was accepted")
	}

	rule.OnMerge, rule.WorkflowIDs = true, []int64{7}
	if got := normalizeGitHubWorkflowStatusRules([]githubWorkflowStatusRule{rule})[0]; len(got.WorkflowIDs) != 0 {
		t.Fatalf("a merge rule kept its workflows: %+v", got)
	}
}
