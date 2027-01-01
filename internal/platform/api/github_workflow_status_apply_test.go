package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/productivity"
)

func TestSuccessfulWorkflowPromotionMovesOnlyLinkedItemsFromConfiguredStatuses(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/repos/acme/girdra/compare/merge-sha...production-sha" {
			http.NotFound(writer, request)

			return
		}

		_ = json.NewEncoder(writer).Encode(map[string]string{"status": "ahead"})
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		githubRepositoryWorkflowStatusMappingsConfigKey: `{"acme/girdra":[{"workflowIds":[10,20],"sourceStatusIds":["deployed","testing"],"targetStatusId":"done"}]}`,
	}, nil)
	fixture.organization.comments = map[string]productivity.ItemComment{}
	list := fixture.organization.lists["dev"]
	list.Statuses = []productivity.ListStatus{
		{ID: "deployed", Name: "Deployed", Group: productivity.StatusActive},
		{ID: "testing", Name: "In review", Group: productivity.StatusActive},
		{ID: "done", Name: "Closed", Group: productivity.StatusDone},
	}
	fixture.organization.lists["dev"] = list
	fixture.organization.items["item-12"] = productivity.Item{
		ID: "item-12", OwnerID: "development@local", ListID: "dev", PublicID: "HS-12",
		Type: "task", Title: "Deploy Girdra", Status: "In review", Version: 1,
	}
	mergedAt := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	fixture.pulls.values["acme/girdra#9"] = github.PullRequest{
		ID: "pull-9", OwnerID: "development@local", WorkspaceID: "projets",
		Repository: "acme/girdra",
		Number:     9, Title: "Livrer Girdra",
		Body: "Girdra-Items: HS-12",
		URL:  "https://github.com/Acme/girdra/pull/9", Merged: true,
		MergeCommitSHA: "merge-sha", MergedAt: &mergedAt,
	}
	fixture.actions.workflows["acme/girdra"] = github.ActionWorkflows{
		Repository: "Acme/girdra",
		Workflows: []github.ActionWorkflow{
			{ID: 10, Name: "Pre-production promotion", State: "active"},
			{ID: 20, Name: "Promotion production", State: "active"},
		},
	}
	fixture.actions.runs[100] = github.ActionRun{
		ID: 100, WorkflowID: 10, Repository: "Acme/girdra", Name: "Pre-production promotion",
		Status: "completed", Conclusion: "success", HeadSHA: "production-sha",
		Branch: "main", UpdatedAt: time.Date(2026, 11, 29, 10, 1, 0, 0, time.UTC),
	}
	currentRun := github.ActionRun{
		ID: 200, WorkflowID: 20, Repository: "Acme/girdra", Name: "Promotion production",
		RunNumber: 21, Status: "completed", Conclusion: "success", HeadSHA: "production-sha",
		Branch: "main", URL: "https://github.com/Acme/girdra/actions/runs/200",
		UpdatedAt: time.Date(2026, 11, 29, 10, 2, 0, 0, time.UTC),
	}
	fixture.actions.runs[currentRun.ID] = currentRun

	ruleMappings, err := decodeGitHubWorkflowStatusMappings(
		fixture.connectors.values[0].Config[githubRepositoryWorkflowStatusMappingsConfigKey],
	)
	if err != nil {
		t.Fatal(err)
	}

	ready, err := fixture.handler.githubWorkflowRuleSucceededOnCommit(
		context.Background(), "development@local", "acme/girdra",
		ruleMappings["acme/girdra"][0], currentRun,
	)
	if err != nil || !ready {
		t.Fatalf("rule did not become ready for shared successful commit: ready=%t, err=%v", ready, err)
	}

	workspace, err := fixture.handler.pullRequestWebhookWorkspace(
		context.Background(), "development@local", fixture.connectors.values[0], "acme/girdra",
	)
	if err != nil || workspace != "projets" {
		t.Fatalf("webhook workspace = %q, err=%v", workspace, err)
	}

	pulls, err := fixture.pulls.List(
		context.Background(), "development@local", workspace, github.PullRequestFilter{Repository: "acme/girdra"},
	)
	if err != nil || len(pulls) != 1 || len(github.ItemReferences(pulls[0].Title, pulls[0].Body)) != 1 {
		t.Fatalf("mapped Pull Requests = %+v, err=%v", pulls, err)
	}

	contains, err := fixture.handler.githubRunContainsCommit(
		context.Background(), "development@local", fixture.connectors.values[0],
		"acme/girdra", "merge-sha", "production-sha",
	)
	if err != nil || !contains {
		t.Fatalf("merged PR commit not recognized in workflow run: contains=%t, err=%v", contains, err)
	}

	applyWebhook(t, fixture, "workflow_run", `{
		"action":"completed",
		"repository":{"full_name":"Acme/girdra"},
		"workflow_run":{
			"id":200,
			"workflow_id":20,
			"name":"Promotion production",
			"run_number":21,
			"run_attempt":1,
			"head_branch":"main",
			"status":"completed",
			"conclusion":"success",
			"head_sha":"production-sha",
			"html_url":"https://github.com/Acme/girdra/actions/runs/200",
			"updated_at":"2026-11-29T10:02:00Z"
		}
	}`)

	item := fixture.organization.items["item-12"]

	expectedCompletion := time.Date(2026, 11, 29, 10, 2, 0, 0, time.UTC)
	if item.Status != "Closed" || item.CompletedAt == nil ||
		!item.CompletedAt.Equal(expectedCompletion) || item.Version != 2 {
		t.Fatalf("item after successful workflow transition = %+v", item)
	}

	if len(fixture.organization.comments) != 1 {
		t.Fatalf("activity comments = %d, want one workflow entry", len(fixture.organization.comments))
	}

	for _, comment := range fixture.organization.comments {
		if !strings.Contains(comment.Body, "Promotion production") ||
			!strings.Contains(comment.Body, "[#21](https://github.com/Acme/girdra/actions/runs/200)") {
			t.Fatalf("workflow activity comment = %+v", comment)
		}
	}

	marker := githubWorkflowTransitionMarker(
		"acme/girdra", 200, ruleMappings["acme/girdra"][0],
	)

	commentPage, err := fixture.handler.organization.SearchItemComments(
		context.Background(), "development@local", "item-12", marker, false, "", 100,
	)
	if err != nil || !pageHasCommentMarker(commentPage.Items, marker) {
		t.Fatalf("workflow transition marker not searchable: page=%+v, err=%v", commentPage, err)
	}

	// Duplicate webhook deliveries do not apply the same transition again.
	applyWebhook(t, fixture, "workflow_run", `{
		"action":"completed",
		"repository":{"full_name":"Acme/girdra"},
		"workflow_run":{
			"id":200,
			"workflow_id":20,
			"name":"Promotion production",
			"run_number":21,
			"run_attempt":1,
			"head_branch":"main",
			"status":"completed",
			"conclusion":"success",
			"head_sha":"production-sha",
			"html_url":"https://github.com/Acme/girdra/actions/runs/200",
			"updated_at":"2026-11-29T10:02:00Z"
		}
	}`)

	if current := fixture.organization.items["item-12"]; current.Version != 2 {
		t.Fatalf("duplicate delivery changed item version: %+v", current)
	}

	if len(fixture.organization.comments) != 1 {
		t.Fatalf("duplicate delivery added another activity comment: %d", len(fixture.organization.comments))
	}
}

func TestWorkflowRunFailureAndUnlinkedItemDoNotTransition(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(writer).Encode(map[string]string{"status": "ahead"})
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		githubRepositoryWorkflowStatusMappingsConfigKey: `{"acme/girdra":[{"workflowIds":[20],"sourceStatusIds":["testing"],"targetStatusId":"done"}]}`,
	}, nil)
	list := fixture.organization.lists["dev"]
	list.Statuses = []productivity.ListStatus{
		{ID: "testing", Name: "In review", Group: productivity.StatusActive},
		{ID: "done", Name: "Closed", Group: productivity.StatusDone},
	}
	fixture.organization.lists["dev"] = list
	fixture.organization.items["item-12"] = productivity.Item{
		ID: "item-12", OwnerID: "development@local", ListID: "dev", PublicID: "HS-12",
		Type: "task", Title: "Deploy Girdra", Status: "In review", Version: 1,
	}
	fixture.actions.workflows["acme/girdra"] = github.ActionWorkflows{
		Repository: "Acme/girdra",
		Workflows:  []github.ActionWorkflow{{ID: 20, Name: "Promotion production", State: "active"}},
	}
	fixture.pulls.values["acme/girdra#9"] = github.PullRequest{
		ID: "pull-9", OwnerID: "development@local", Repository: "Acme/girdra",
		Number: 9, Title: "Livrer Girdra", Body: "Girdra-Items: HS-13",
		URL: "https://github.com/Acme/girdra/pull/9", Merged: true,
		MergeCommitSHA: "merge-sha",
	}

	applyWebhook(t, fixture, "workflow_run", `{
		"action":"completed",
		"repository":{"full_name":"Acme/girdra"},
		"workflow_run":{
			"id":201,
			"workflow_id":20,
			"name":"Promotion production",
			"run_number":22,
			"run_attempt":1,
			"head_branch":"main",
			"status":"completed",
			"conclusion":"failure",
			"head_sha":"production-sha",
			"html_url":"https://github.com/Acme/girdra/actions/runs/201",
			"updated_at":"2026-11-29T10:02:00Z"
		}
	}`)

	if item := fixture.organization.items["item-12"]; item.Status != "In review" || item.Version != 1 {
		t.Fatalf("failed workflow changed item: %+v", item)
	}

	fixture.pulls.values["acme/girdra#9"] = github.PullRequest{
		ID: "pull-9", OwnerID: "development@local", WorkspaceID: "projets",
		Repository: "acme/girdra", Number: 9, Title: "Livrer Girdra",
		Body: "Girdra-Items: HS-13", URL: "https://github.com/Acme/girdra/pull/9",
		Merged: true, MergeCommitSHA: "merge-sha",
	}

	unlinkedRun := webhook(fixture, "workflow_run", `{
		"action":"completed",
		"repository":{"full_name":"Acme/girdra"},
		"workflow_run":{
			"id":202,
			"workflow_id":20,
			"name":"Promotion production",
			"run_number":23,
			"run_attempt":1,
			"head_branch":"main",
			"status":"completed",
			"conclusion":"success",
			"head_sha":"production-sha",
			"html_url":"https://github.com/Acme/girdra/actions/runs/202",
			"updated_at":"2026-11-29T10:03:00Z"
		}
	}`)
	// An unknown reference is reported in the synchronization errors without
	// failing the delivery, so a retry does not delay the other cards.
	if err := fixture.handler.ApplyGitHubWebhook(context.Background(), unlinkedRun); err != nil {
		t.Fatalf("unknown Girdra item failed the delivery: %v", err)
	}

	if !slices.ContainsFunc(fixture.syncErrors.values, func(value github.SyncError) bool {
		return strings.Contains(value.Detail.Message, "HS-13") && strings.Contains(value.Detail.Message, "#9")
	}) {
		t.Fatalf("unknown Girdra item was not reported: %+v", fixture.syncErrors.values)
	}

	if item := fixture.organization.items["item-12"]; item.Status != "In review" || item.Version != 1 {
		t.Fatalf("successful workflow changed an item not linked to the merged PR: %+v", item)
	}
}

func TestPausedWorkflowRuleMovesNoItem(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(writer).Encode(map[string]string{"status": "ahead"})
	}))
	defer gitHub.Close()

	// The active rule is the control: the same delivery does move the item.
	for paused, want := range map[bool]string{false: "Closed", true: "In review"} {
		t.Run(fmt.Sprintf("paused=%t", paused), func(t *testing.T) {
			fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
				githubRepositoryWorkflowStatusMappingsConfigKey: fmt.Sprintf(
					`{"acme/girdra":[{"workflowIds":[20],"sourceStatusIds":["testing"],"targetStatusId":"done","paused":%t}]}`,
					paused,
				),
			}, nil)
			fixture.organization.comments = map[string]productivity.ItemComment{}
			list := fixture.organization.lists["dev"]
			list.Statuses = []productivity.ListStatus{
				{ID: "testing", Name: "In review", Group: productivity.StatusActive},
				{ID: "done", Name: "Closed", Group: productivity.StatusDone},
			}
			fixture.organization.lists["dev"] = list
			fixture.organization.items["item-12"] = productivity.Item{
				ID: "item-12", OwnerID: "development@local", ListID: "dev", PublicID: "HS-12",
				Type: "task", Title: "Ship", Status: "In review", Version: 1,
			}
			mergedAt := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
			fixture.pulls.values["acme/girdra#9"] = github.PullRequest{
				ID: "pull-9", OwnerID: "development@local", WorkspaceID: "projets",
				Repository: "acme/girdra", Number: 9, Title: "Ship", Body: "Girdra-Items: HS-12",
				URL: "https://github.com/Acme/girdra/pull/9", Merged: true,
				MergeCommitSHA: "merge-sha", MergedAt: &mergedAt,
			}
			fixture.actions.workflows["acme/girdra"] = github.ActionWorkflows{
				Repository: "acme/girdra",
				Workflows:  []github.ActionWorkflow{{ID: 20, Name: "Production", State: "active"}},
			}

			applyWebhook(t, fixture, "workflow_run", `{
				"action":"completed",
				"repository":{"full_name":"Acme/girdra"},
				"workflow_run":{
					"id":200,"workflow_id":20,"name":"Production","run_number":21,"run_attempt":1,
					"head_branch":"main","status":"completed","conclusion":"success",
					"head_sha":"production-sha",
					"html_url":"https://github.com/Acme/girdra/actions/runs/200",
					"updated_at":"2026-11-29T10:02:00Z"
				}
			}`)

			if item := fixture.organization.items["item-12"]; item.Status != want {
				t.Fatalf("status = %q, want %q", item.Status, want)
			}
		})
	}
}

func TestStaleSuccessfulWorkflowDeliveryCannotOverridePersistedFailure(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		githubRepositoryWorkflowStatusMappingsConfigKey: `{"acme/girdra":[{"workflowIds":[20],"sourceStatusIds":["testing"],"targetStatusId":"done"}]}`,
	}, nil)
	fixture.organization.items["item-12"] = productivity.Item{
		ID: "item-12", OwnerID: "development@local", ListID: "dev", PublicID: "HS-12",
		Type: "task", Title: "Deploy Girdra", Status: "In review", Version: 1,
	}
	fixture.actions.workflows["acme/girdra"] = github.ActionWorkflows{
		Repository: "acme/girdra",
		Workflows:  []github.ActionWorkflow{{ID: 20, Name: "Promotion production", State: "active"}},
	}
	fixture.actions.runs[200] = github.ActionRun{
		ID: 200, WorkflowID: 20, Repository: "acme/girdra", Status: "completed",
		Conclusion: "failure", HeadSHA: "production-sha",
		UpdatedAt: time.Date(2026, 11, 29, 10, 3, 0, 0, time.UTC),
	}

	applyWebhook(t, fixture, "workflow_run", `{
		"action":"completed",
		"repository":{"full_name":"Acme/girdra"},
		"workflow_run":{
			"id":200,
			"workflow_id":20,
			"name":"Promotion production",
			"run_number":23,
			"run_attempt":1,
			"head_branch":"main",
			"status":"completed",
			"conclusion":"success",
			"head_sha":"production-sha",
			"html_url":"https://github.com/Acme/girdra/actions/runs/200",
			"updated_at":"2026-11-29T10:02:00Z"
		}
	}`)

	if item := fixture.organization.items["item-12"]; item.Status != "In review" || item.Version != 1 {
		t.Fatalf("stale success changed item after newer failed attempt: %+v", item)
	}
}

// A promotion run used to compare every merged Pull Request of the repository
// with the run before moving any card, about a minute on Girdra. Only the Pull
// Requests that still reference a movable item are compared now.
func TestSuccessfulWorkflowComparesOnlyPullRequestsOfMovableItems(t *testing.T) {
	var compares atomic.Int32

	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.HasPrefix(request.URL.Path, "/repos/acme/girdra/compare/") {
			http.NotFound(writer, request)

			return
		}

		compares.Add(1)

		_ = json.NewEncoder(writer).Encode(map[string]string{"status": "ahead"})
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		githubRepositoryWorkflowStatusMappingsConfigKey: `{"acme/girdra":[{"workflowIds":[20],"sourceStatusIds":["deploy"],"targetStatusId":"done"}]}`,
	}, nil)
	fixture.organization.comments = map[string]productivity.ItemComment{}
	list := fixture.organization.lists["dev"]
	list.Statuses = []productivity.ListStatus{
		{ID: "deploy", Name: "To deploy", Group: productivity.StatusActive},
		{ID: "done", Name: "Closed", Group: productivity.StatusDone},
	}
	fixture.organization.lists["dev"] = list
	fixture.actions.workflows["acme/girdra"] = github.ActionWorkflows{
		Repository: "Acme/girdra",
		Workflows:  []github.ActionWorkflow{{ID: 20, Name: "Promotion production", State: "active"}},
	}

	mergedAt := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)

	// Fifty delivered cards, already closed, still referenced by old PRs.
	for number := 1; number <= 50; number++ {
		publicID := fmt.Sprintf("HS-%d", 100+number)
		fixture.organization.items["old-"+publicID] = productivity.Item{
			ID: "old-" + publicID, OwnerID: "development@local", ListID: "dev", PublicID: publicID,
			Type: "task", Title: "Delivered", Status: "Closed", Version: 1,
		}
		fixture.pulls.values[fmt.Sprintf("acme/girdra#%d", number)] = github.PullRequest{
			ID: fmt.Sprintf("pull-%d", number), OwnerID: "development@local", WorkspaceID: "projets",
			Repository: "acme/girdra", Number: number, Title: "Closes " + publicID,
			Merged: true, MergeCommitSHA: fmt.Sprintf("old-sha-%d", number), MergedAt: &mergedAt,
		}
	}

	fixture.organization.items["item-12"] = productivity.Item{
		ID: "item-12", OwnerID: "development@local", ListID: "dev", PublicID: "HS-12",
		Type: "task", Title: "To deliver", Status: "To deploy", Version: 1,
	}
	fixture.pulls.values["acme/girdra#60"] = github.PullRequest{
		ID: "pull-60", OwnerID: "development@local", WorkspaceID: "projets",
		Repository: "acme/girdra", Number: 60, Title: "Closes HS-12",
		Merged: true, MergeCommitSHA: "merge-sha", MergedAt: &mergedAt,
	}

	// Merged after the run was created: it cannot be in the deployed commit.
	lateMerge := time.Date(2026, 11, 29, 11, 0, 0, 0, time.UTC)
	fixture.organization.items["item-13"] = productivity.Item{
		ID: "item-13", OwnerID: "development@local", ListID: "dev", PublicID: "HS-13",
		Type: "task", Title: "Not delivered yet", Status: "To deploy", Version: 1,
	}
	fixture.pulls.values["acme/girdra#61"] = github.PullRequest{
		ID: "pull-61", OwnerID: "development@local", WorkspaceID: "projets",
		Repository: "acme/girdra", Number: 61, Title: "Closes HS-13",
		Merged: true, MergeCommitSHA: "late-sha", MergedAt: &lateMerge,
	}

	payload := `{
		"action":"completed",
		"repository":{"full_name":"Acme/girdra"},
		"workflow_run":{
			"id":300,
			"workflow_id":20,
			"name":"Promotion production",
			"run_number":22,
			"run_attempt":1,
			"head_branch":"main",
			"status":"completed",
			"conclusion":"success",
			"head_sha":"production-sha",
			"html_url":"https://github.com/Acme/girdra/actions/runs/300",
			"created_at":"2026-11-29T10:00:00Z",
			"updated_at":"2026-11-29T10:05:00Z"
		}
	}`
	applyWebhook(t, fixture, "workflow_run", payload)

	if got := compares.Load(); got != 1 {
		t.Fatalf("GitHub comparisons = %d, want 1 for the only movable item", got)
	}

	if item := fixture.organization.items["item-12"]; item.Status != "Closed" || item.Version != 2 {
		t.Fatalf("linked item not moved on webhook reception: %+v", item)
	}

	if item := fixture.organization.items["item-13"]; item.Status != "To deploy" || item.Version != 1 {
		t.Fatalf("item merged after the run was moved: %+v", item)
	}

	// The worker replays the same delivery: no second transition or comment,
	// and nothing left to compare.
	applyWebhook(t, fixture, "workflow_run", payload)

	if item := fixture.organization.items["item-12"]; item.Version != 2 {
		t.Fatalf("replayed delivery moved the item again: %+v", item)
	}

	if len(fixture.organization.comments) != 1 {
		t.Fatalf("activity comments = %d, want one", len(fixture.organization.comments))
	}

	if got := compares.Load(); got != 1 {
		t.Fatalf("replayed delivery compared again: %d", got)
	}
}

func TestGitHubActionsSynchronizationAppliesSuccessfulWorkflowStatusRules(t *testing.T) {
	run := `{"id":300,"workflow_id":20,"name":"Promotion","run_number":22,"run_attempt":1,"event":"push","head_branch":"main","status":"completed","conclusion":"success","head_sha":"merge-sha","html_url":"https://github.com/Acme/girdra/actions/runs/300","created_at":"2026-11-29T10:00:00Z","updated_at":"2026-11-29T10:05:00Z"}`

	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/repos/acme/girdra/actions/workflows":
			_, _ = writer.Write([]byte(`{"workflows":[{"id":20,"name":"Promotion","state":"active"}]}`))
		case "/repos/acme/girdra/actions/runs",
			"/repos/acme/girdra/actions/workflows/20/runs":
			_, _ = writer.Write([]byte(`{"workflow_runs":[` + run + `]}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		githubRepositoryWorkflowStatusMappingsConfigKey: `{"acme/girdra":[{"workflowIds":[20],"sourceStatusIds":["testing"],"targetStatusId":"done"}]}`,
	}, nil)
	fixture.organization.comments = map[string]productivity.ItemComment{}
	fixture.organization.lists["dev"] = productivity.OrganizationList{
		ID: "dev", OwnerID: "[REDACTED]@local", Name: "Dev", Domain: "follow_up_list", SpaceID: "projets",
		Statuses: []productivity.ListStatus{
			{ID: "testing", Name: "In review", Group: productivity.StatusActive},
			{ID: "done", Name: "Closed", Group: productivity.StatusDone},
		},
	}
	fixture.organization.items["item-12"] = productivity.Item{
		ID: "item-12", OwnerID: "[REDACTED]@local", ListID: "dev", PublicID: "HS-12",
		Type: "task", Title: "Deploy Girdra", Status: "In review", Version: 1,
	}
	fixture.pulls.values["acme/girdra#9"] = github.PullRequest{
		ID: "pull-9", OwnerID: "[REDACTED]@local", WorkspaceID: "projets", Repository: "acme/girdra",
		Number: 9, Title: "Deploy Girdra", Body: "Girdra-Items: HS-12",
		URL: "https://github.com/Acme/girdra/pull/9", Merged: true, MergeCommitSHA: "merge-sha",
	}

	if _, err := fixture.handler.refreshGitHubActions(
		context.Background(), "[REDACTED]@local", fixture.connectors.values[0], "token", "acme/girdra",
	); err != nil {
		t.Fatal(err)
	}

	item := fixture.organization.items["item-12"]
	if item.Status != "Closed" || item.Version != 2 {
		t.Fatalf("item after Actions synchronization = %+v", item)
	}

	if len(fixture.organization.comments) != 1 {
		t.Fatalf("workflow activity comments = %d, want one", len(fixture.organization.comments))
	}

	if _, err := fixture.handler.refreshGitHubActions(
		context.Background(), "[REDACTED]@local", fixture.connectors.values[0], "token", "acme/girdra",
	); err != nil {
		t.Fatal(err)
	}

	if item := fixture.organization.items["item-12"]; item.Version != 2 {
		t.Fatalf("repeated Actions synchronization changed the item: %+v", item)
	}

	if len(fixture.organization.comments) != 1 {
		t.Fatalf("repeated Actions synchronization added activity: %d comments", len(fixture.organization.comments))
	}
}
