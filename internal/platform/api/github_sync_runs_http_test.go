package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/itemcompletion"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/config"
	platformgithub "go.girdra.dev/girdra/internal/platform/github"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/recurrence"
	"go.girdra.dev/girdra/internal/settings"
)

type memoryGitHubIssueLinks struct {
	mu     sync.Mutex
	values []github.IssueLink
}

func (r *memoryGitHubIssueLinks) List(_ context.Context, owner, workspace string) ([]github.IssueLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := []github.IssueLink{}

	for _, value := range r.values {
		if value.OwnerID == owner && (workspace == "" || value.WorkspaceID == workspace) {
			result = append(result, value)
		}
	}

	return result, nil
}

func (r *memoryGitHubIssueLinks) GetByItem(_ context.Context, owner, item string) (github.IssueLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, value := range r.values {
		if value.OwnerID == owner && value.ItemID == item {
			return value, nil
		}
	}

	return github.IssueLink{}, github.ErrIssueLinkNotFound
}

func (r *memoryGitHubIssueLinks) GetByIssue(
	_ context.Context,
	owner, repository string,
	number int,
) (github.IssueLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, value := range r.values {
		if value.OwnerID == owner && value.Repository == repository && value.IssueNumber == number {
			return value, nil
		}
	}

	return github.IssueLink{}, github.ErrIssueLinkNotFound
}

func (r *memoryGitHubIssueLinks) Create(_ context.Context, value github.IssueLink) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.values = append(r.values, value)

	return nil
}

func (r *memoryGitHubIssueLinks) Update(
	_ context.Context,
	value github.IssueLink,
	expectedVersion uint64,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for index := range r.values {
		if r.values[index].ID == value.ID {
			if r.values[index].Version != expectedVersion {
				return github.ErrIssueLinkConflict
			}

			r.values[index] = value

			return nil
		}
	}

	return github.ErrIssueLinkNotFound
}

type memoryGitHubPullRequests struct {
	mu     sync.Mutex
	values map[string]github.PullRequest
}

func (r *memoryGitHubPullRequests) List(
	_ context.Context,
	owner, workspace string,
	filter github.PullRequestFilter,
) ([]github.PullRequest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := []github.PullRequest{}

	for _, value := range r.values {
		mentions := filter.Mentions == "" && len(filter.MentionsAny) == 0
		if filter.Mentions != "" {
			mentions = strings.Contains(strings.ToUpper(value.Title+" "+value.Body), strings.ToUpper(filter.Mentions))
		}

		for _, publicID := range filter.MentionsAny {
			mentions = mentions || strings.Contains(
				strings.ToUpper(value.Title+" "+value.Body),
				strings.ToUpper(publicID),
			)
		}

		sameWorkspace := value.WorkspaceID == workspace ||
			(workspace == "" && (filter.Mentions != "" || len(filter.MentionsAny) != 0))

		if value.OwnerID == owner && sameWorkspace && mentions &&
			(filter.Repository == "" || value.Repository == filter.Repository) {
			result = append(result, value)
		}
	}

	return result, nil
}

func (r *memoryGitHubPullRequests) Upsert(_ context.Context, value github.PullRequest) error {
	if err := value.Validate(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.values[fmt.Sprintf("%s|%s|%d", value.WorkspaceID, value.Repository, value.Number)] = value

	return nil
}

type memoryGitHubSyncErrors struct {
	mu     sync.Mutex
	values []github.SyncError
}

type memoryActionsWebhookEvents struct {
	values []github.WebhookEvent
}

func (r *memoryActionsWebhookEvents) SaveIfAbsent(_ context.Context, event github.WebhookEvent) (bool, error) {
	r.values = append(r.values, event)

	return true, nil
}

func (r *memoryActionsWebhookEvents) ClaimPending(
	context.Context,
	time.Time,
	time.Duration,
) (github.WebhookEvent, error) {
	return github.WebhookEvent{}, github.ErrWebhookEventNotFound
}

func (*memoryActionsWebhookEvents) MarkProcessed(context.Context, string, time.Time) error {
	return nil
}

func (*memoryActionsWebhookEvents) MarkFailed(context.Context, string, message.Detail, time.Time) error {
	return nil
}

func (r *memoryActionsWebhookEvents) List(_ context.Context, connectorID, _ string) ([]github.WebhookEvent, error) {
	result := make([]github.WebhookEvent, 0, len(r.values))
	for _, event := range r.values {
		for _, id := range event.ConnectorIDs {
			if id == connectorID {
				result = append(result, event)

				break
			}
		}
	}

	return result, nil
}

func (r *memoryActionsWebhookEvents) ListRecent(
	ctx context.Context,
	connectorID, eventType, repository string,
	_ int64,
) ([]github.WebhookEvent, error) {
	values, err := r.List(ctx, connectorID, "")
	if err != nil {
		return nil, err
	}

	result := make([]github.WebhookEvent, 0, len(values))
	for _, event := range values {
		if event.Event == eventType && strings.EqualFold(event.Repository, repository) {
			result = append(result, event)
		}
	}

	return result, nil
}

func (r *memoryGitHubSyncErrors) Save(_ context.Context, value github.SyncError) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.values = append(r.values, value)

	return nil
}

func (r *memoryGitHubSyncErrors) List(_ context.Context, _, _ string) ([]github.SyncError, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]github.SyncError(nil), r.values...), nil
}

type githubSyncFixture struct {
	server       *httptest.Server
	handler      *Handler
	connectorID  string
	connectors   *webhookConnectorRepository
	organization *organizationHTTPRepo
	issueLinks   *memoryGitHubIssueLinks
	pulls        *memoryGitHubPullRequests
	syncErrors   *memoryGitHubSyncErrors
	actions      *memoryGitHubActions
}

func newGitHubSyncFixture(
	t *testing.T,
	gitHub *httptest.Server,
	configValues map[string]string,
	secrets map[string]string,
) githubSyncFixture {
	t.Helper()

	connectorConfig := map[string]string{
		"appId":                  "1",
		"clientId":               "client",
		"callbackUrl":            "http://localhost/api/github/callback",
		"installationId":         "42",
		"repositories":           "Acme/girdra",
		"repositoryListMappings": `{"acme/girdra":"dev"}`,
	}
	for key, value := range configValues {
		connectorConfig[key] = value
	}

	connectorSecrets := map[string]string{"accessToken": "token", "clientSecret": "secret"}
	for key, value := range secrets {
		connectorSecrets[key] = value
	}

	value, err := connector.New(
		"development@local", "", connector.ProviderGitHub, connector.ProviderGitHub,
		connector.ScopeUser, connectorConfig, connectorSecrets, fixedClock{}.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}

	value.Status = connector.StatusActive

	fixture := githubSyncFixture{
		connectorID: value.ID,
		connectors:  &webhookConnectorRepository{values: []connector.Connector{value}},
		organization: &organizationHTTPRepo{
			lists: map[string]productivity.OrganizationList{
				"dev": {
					ID:      "dev",
					OwnerID: "development@local",
					Name:    "Dev",
					Domain:  "follow_up_list",
					SpaceID: "projets",
					Version: 1,
				},
			},
			items:   map[string]productivity.Item{},
			fields:  map[string]productivity.FieldDefinition{},
			spaces:  map[string]productivity.Space{},
			folders: map[string]productivity.Folder{},
		},
		issueLinks: &memoryGitHubIssueLinks{},
		pulls:      &memoryGitHubPullRequests{values: map[string]github.PullRequest{}},
		syncErrors: &memoryGitHubSyncErrors{},
		actions:    newMemoryGitHubActions(),
	}

	fixture.server = testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled:  true,
			SessionSecret: "a secret long enough for secure session cookies",
			Version:       1,
			UpdatedAt:     fixedClock{}.Now(),
		}},
		func(h *Handler) {
			fixture.handler = h
			h.connectors = connector.NewService(fixture.connectors, fixedClock{})
			h.organization = productivity.NewOrganizationService(fixture.organization, fixedClock{})
			h.githubIssueLinks = github.NewIssueLinkService(fixture.issueLinks)
			h.githubPullRequests = fixture.pulls
			h.githubSyncErrors = fixture.syncErrors
			h.githubActions = fixture.actions
			h.githubAPIBaseURL = gitHub.URL
			h.githubOAuthBaseURL = gitHub.URL
		},
	)
	t.Cleanup(fixture.server.Close)

	return fixture
}

func TestGitHubActionsHTTPRequiresMappedListAndKeepsConnectorOwnerRepositoryBounds(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		"repositories":           "Acme/girdra,Acme/other",
		"repositoryListMappings": `{"acme/girdra":"dev","acme/other":"other-list"}`,
	}, nil)
	fixture.organization.lists["other-list"] = productivity.OrganizationList{
		ID: "other-list", OwnerID: "development@local", Name: "Other", SpaceID: "projets", Version: 1,
	}

	foreign, err := connector.New(
		"someone-else", "", connector.ProviderGitHub, connector.ProviderGitHub,
		connector.ScopeUser, map[string]string{
			"repositories": "Acme/girdra",
		}, map[string]string{"accessToken": "token"}, fixedClock{}.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}

	foreign.Status = connector.StatusActive
	fixture.connectors.values = append(fixture.connectors.values, foreign)

	fixture.handler.githubEvents = &memoryActionsWebhookEvents{values: []github.WebhookEvent{
		{
			OwnerID:    "development@local",
			Event:      "workflow_run",
			Repository: "Acme/girdra",
			ConnectorIDs: []string{
				fixture.connectorID,
			},
			Payload: []byte(
				`{"repository":{"full_name":"Acme/girdra"},"workflow_run":{"id":42,"name":"CI","run_number":7,"run_attempt":1,"event":"push","head_branch":"main","status":"completed","conclusion":"success","html_url":"https://github.com/Acme/girdra/actions/runs/42","actor":{"login":"Acme"},"head_sha":"abc"}}`,
			),
		},
		{
			OwnerID:    "other-owner",
			Event:      "workflow_run",
			Repository: "Acme/girdra",
			ConnectorIDs: []string{
				fixture.connectorID,
			},
			Payload: []byte(
				`{"repository":{"full_name":"Acme/girdra"},"workflow_run":{"id":43,"name":"Other owner","run_number":8,"html_url":"https://github.com/Acme/girdra/actions/runs/43"}}`,
			),
		},
		{
			OwnerID:    "development@local",
			Event:      "workflow_run",
			Repository: "Acme/girdra",
			ConnectorIDs: []string{
				"another-connector",
			},
			Payload: []byte(
				`{"repository":{"full_name":"Acme/girdra"},"workflow_run":{"id":44,"name":"Other connector","run_number":9,"html_url":"https://github.com/Acme/girdra/actions/runs/44"}}`,
			),
		},
	}}

	request := func(connectorID, repository, listID string) *http.Response {
		t.Helper()

		url := fixture.server.URL + "/api/v1/connectors/" + connectorID + "/github/actions?repository=" + repository + "&listId=" + listID

		httpRequest, requestErr := http.NewRequest(http.MethodGet, url, nil)
		if requestErr != nil {
			t.Fatal(requestErr)
		}

		response, requestErr := http.DefaultClient.Do(httpRequest)
		if requestErr != nil {
			t.Fatal(requestErr)
		}

		return response
	}

	response := request(fixture.connectorID, "Acme%2Fgirdra", "dev")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("mapped repository/list status = %d", response.StatusCode)
	}

	var runs []githubActionRunDTO
	if err := json.NewDecoder(response.Body).Decode(&runs); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if len(runs) != 1 || runs[0].ID != 42 {
		t.Fatalf("bounded runs = %#v", runs)
	}

	for _, test := range []struct {
		name, connectorID, repository, listID string
		wantStatus                            int
	}{
		{name: "different list", connectorID: fixture.connectorID, repository: "Acme%2Fgirdra", listID: "other-list", wantStatus: http.StatusUnprocessableEntity},
		{name: "unmapped repository", connectorID: fixture.connectorID, repository: "Acme%2Funknown", listID: "dev", wantStatus: http.StatusUnprocessableEntity},
		{name: "another owner's connector", connectorID: foreign.ID, repository: "Acme%2Fgirdra", listID: "dev", wantStatus: http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := request(test.connectorID, test.repository, test.listID)

			_ = response.Body.Close()
			if response.StatusCode != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, test.wantStatus)
			}
		})
	}
}

func (f githubSyncFixture) post(t *testing.T, path string) githubSyncRunDTO {
	t.Helper()

	response, err := http.Post(
		f.server.URL+"/api/v1/connectors/"+f.connectorID+"/github/"+path,
		"application/json",
		strings.NewReader(`{}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s status = %d", path, response.StatusCode)
	}

	raw, _ := io.ReadAll(response.Body)

	var value githubSyncRunDTO
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}

	return value
}

func (f githubSyncFixture) waitFinished(t *testing.T) githubSyncRunDTO {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		response, err := http.Get(f.server.URL + "/api/v1/connectors/" + f.connectorID + "/github/sync-status")
		if err != nil {
			t.Fatal(err)
		}

		var value githubSyncRunDTO

		decodeErr := json.NewDecoder(response.Body).Decode(&value)
		_ = response.Body.Close()

		if decodeErr != nil {
			t.Fatal(decodeErr)
		}

		if value.Status != githubSyncRunning {
			return value
		}

		time.Sleep(20 * time.Millisecond)
	}

	t.Fatal("GitHub synchronization did not finish")

	return githubSyncRunDTO{}
}

func TestGitHubReconcileRunsInBackgroundAndKeepsPullRequestsWhenIssuesFail(t *testing.T) {
	var reviewCalls, checkCalls atomic.Int32

	release := make(chan struct{})

	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/acme/girdra/issues":
			http.Error(w, "boom", http.StatusForbidden)
		case r.URL.Path == "/repos/acme/girdra/pulls":
			<-release

			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"number": 2, "node_id": "PR_2", "title": "Deux", "html_url": "https://github.test/pr/2",
					"state": "open", "created_at": "2026-11-20T10:00:00Z", "updated_at": "2026-11-21T10:00:00Z",
					"head": map[string]any{"sha": "abc", "ref": "feature"}, "base": map[string]any{"ref": "main"},
					"user": map[string]any{"login": "Acme"},
				},
				{
					"number": 1, "node_id": "PR_1", "title": "Un", "html_url": "https://github.test/pr/1",
					"state": "closed", "merged_at": "2026-11-19T10:00:00Z",
					"created_at": "2026-11-18T10:00:00Z", "updated_at": "2026-11-19T10:00:00Z",
					"head": map[string]any{"sha": "def", "ref": "old"}, "base": map[string]any{"ref": "main"},
					"user": map[string]any{"login": "Acme"},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/reviews"):
			reviewCalls.Add(1)

			_ = json.NewEncoder(w).Encode([]map[string]any{{"state": "APPROVED"}})
		case strings.HasSuffix(r.URL.Path, "/check-runs"):
			checkCalls.Add(1)

			_ = json.NewEncoder(w).Encode(map[string]any{
				"check_runs": []map[string]any{{"status": "completed", "conclusion": "success"}},
			})
		case r.URL.Path == "/repos/acme/girdra/actions/workflows":
			_ = json.NewEncoder(w).Encode(map[string]any{"workflows": []any{}})
		case r.URL.Path == "/repos/acme/girdra/actions/runs":
			_ = json.NewEncoder(w).Encode(map[string]any{"workflow_runs": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)

	// The endpoint answers while GitHub is still being read: the
	// synchronization no longer depends on the proxy timeout.
	started := fixture.post(t, "reconcile")
	if started.Status != githubSyncRunning || started.Kind != githubSyncKindReconcile {
		t.Fatalf("started run = %#v", started)
	}

	if again := fixture.post(
		t,
		"reconcile",
	); again.Status != githubSyncRunning ||
		again.StartedAt != started.StartedAt {
		t.Fatalf("a second request must return the run in progress, got %#v", again)
	}

	close(release)

	finished := fixture.waitFinished(t)
	if finished.Status != githubSyncPartial || finished.PullRequests != 2 || len(finished.Errors) != 1 ||
		!strings.Contains(finished.Errors[0].Message, "The GitHub issues cannot be read") {
		t.Fatalf("finished run = %#v", finished)
	}

	if len(fixture.pulls.values) != 2 || reviewCalls.Load() != 2 || checkCalls.Load() != 2 {
		t.Fatalf(
			"pulls = %d, reviews = %d, checks = %d",
			len(fixture.pulls.values),
			reviewCalls.Load(),
			checkCalls.Load(),
		)
	}

	for _, value := range fixture.pulls.values {
		if value.WorkspaceID != "projets" || value.ReviewState != "approved" || value.ChecksState != "success" {
			t.Fatalf("projected pull request = %#v", value)
		}
	}

	if len(fixture.syncErrors.values) != 1 || fixture.syncErrors.values[0].Repository != "acme/girdra" {
		t.Fatalf("journal = %#v", fixture.syncErrors.values)
	}

	fixture.post(t, "reconcile")

	if again := fixture.waitFinished(t); again.PullRequests != 2 {
		t.Fatalf("second run = %#v", again)
	}

	if reviewCalls.Load() != 2 || checkCalls.Load() != 2 {
		t.Fatalf(
			"unchanged pull requests were re-read: reviews = %d, checks = %d",
			reviewCalls.Load(),
			checkCalls.Load(),
		)
	}
}

func TestGitHubIssueSyncCreatesCardsInBackground(t *testing.T) {
	var (
		closed atomic.Bool
		stale  atomic.Bool
	)

	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/girdra/issues" {
			http.NotFound(w, r)

			return
		}

		state := "open"
		updatedAt := "2026-11-02T11:00:00Z"
		title := "Bug"
		body := "Description source\n\n<!-- house:item-id=old-item -->"

		var closedAt any

		if closed.Load() {
			state = "closed"
			updatedAt = "2026-11-02T12:00:00Z"
			closedAt = "2026-11-03T12:00:00Z"
		}

		if stale.Load() {
			state = "open"
			updatedAt = "2026-11-02T10:00:00Z"
			title = "Older title"
			body = "Older description"
		}

		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"number":       7,
				"node_id":      "I_7",
				"title":        title,
				"body":         body,
				"html_url":     "https://github.test/7",
				"state":        state,
				"state_reason": "completed",
				"created_at":   "2026-11-01T10:00:00Z",
				"updated_at":   updatedAt,
				"closed_at":    closedAt,
				"user":         map[string]any{"login": "octocat"},
				"assignees":    []map[string]any{{"login": "ada"}},
				"labels":       []map[string]any{{"name": "bug"}},
				"milestone":    map[string]any{"title": "v1"},
			},
			{"number": 8, "node_id": "PR_8", "title": "PR", "pull_request": map[string]any{}},
		})
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		githubRepositoryStatusMappingsConfigKey: `{"acme/girdra":{"open":"default:doing","closed":"default:done"}}`,
	}, nil)

	fixture.post(t, "sync-issues")

	finished := fixture.waitFinished(t)
	if finished.Status != githubSyncSucceeded || finished.IssuesCreated != 1 || len(fixture.issueLinks.values) != 1 {
		t.Fatalf("finished run = %#v, links = %d", finished, len(fixture.issueLinks.values))
	}

	link := fixture.issueLinks.values[0]

	item := fixture.organization.items[link.ItemID]
	if item.Status != "In progress" || item.Owner != "" || item.CreatedAt.IsZero() ||
		item.Description != "Description source" {
		t.Fatalf("created Girdra item = %#v", item)
	}

	if link.SourceCreatedAt.Format(time.RFC3339) != "2026-11-01T10:00:00Z" ||
		link.SourceUpdatedAt.Format(time.RFC3339) != "2026-11-02T11:00:00Z" ||
		link.SourceClosedAt != nil || link.StateReason != "completed" || link.Author != "octocat" ||
		len(link.Assignees) != 1 || link.Assignees[0] != "ada" || len(link.Labels) != 1 ||
		link.Labels[0] != "bug" || link.Milestone != "v1" {
		t.Fatalf("GitHub source metadata = %#v", link)
	}

	// Changes to the target list status must not erase Girdra-owned data or
	// replace the linked card, even when the Issue title/body are unchanged.
	item.Owner = "girdra-user"
	item.Fields = map[string]productivity.CustomValue{"tag": {Type: productivity.FieldText, Text: "keep"}}
	item.DueAt = ptrTime(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	item.CreatedAt = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	fixture.organization.items[link.ItemID] = item

	closed.Store(true)

	fixture.post(t, "sync-issues")

	if again := fixture.waitFinished(
		t,
	); again.IssuesCreated != 0 || again.IssuesUpdated != 1 ||
		again.IssuesSkipped != 0 {
		t.Fatalf("second run = %#v", again)
	}

	if len(fixture.issueLinks.values) != 1 || fixture.issueLinks.values[0].ID != link.ID ||
		fixture.organization.items[link.ItemID].Status != "Closed" {
		t.Fatalf(
			"linked issue was recreated or status stayed stale: %#v %#v",
			fixture.issueLinks.values,
			fixture.organization.items[link.ItemID],
		)
	}

	item = fixture.organization.items[link.ItemID]
	if item.Owner != "girdra-user" || item.CreatedAt != time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC) ||
		item.DueAt == nil || item.Fields["tag"].Text != "keep" {
		t.Fatalf("Girdra-owned item data was overwritten: %#v", item)
	}

	fixture.post(t, "sync-issues")

	if identicalRun := fixture.waitFinished(t); identicalRun.IssuesUpdated != 0 || identicalRun.IssuesSkipped != 1 {
		t.Fatalf("unchanged linked Issue counters = %#v", identicalRun)
	}

	stale.Store(true)
	fixture.post(t, "sync-issues")

	if staleRun := fixture.waitFinished(t); staleRun.IssuesUpdated != 0 || staleRun.IssuesSkipped != 1 {
		t.Fatalf("stale source snapshot was not skipped: %#v", staleRun)
	}

	item = fixture.organization.items[link.ItemID]
	if fixture.issueLinks.values[0].State != "closed" || item.Status != "Closed" ||
		item.Title != "Bug" || item.Description != "Description source" {
		t.Fatalf("stale snapshot replaced newer source: link=%#v item=%#v", fixture.issueLinks.values[0], item)
	}
}

func ptrTime(value time.Time) *time.Time { return &value }

func TestGitHubIssueSyncUpdatesLinkedCardsWithoutRepositoryListMapping(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/girdra/issues" {
			http.NotFound(w, r)

			return
		}

		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"number": 7, "node_id": "I_7", "title": "Bug", "body": "Description source",
				"html_url": "https://github.test/7", "state": "closed",
				"created_at": "2026-11-01T10:00:00Z", "updated_at": "2026-11-02T12:00:00Z",
			},
			{
				"number": 9, "node_id": "I_9", "title": "New", "body": "Unlinked issue",
				"html_url": "https://github.test/9", "state": "open",
				"created_at": "2026-11-01T10:00:00Z", "updated_at": "2026-11-02T12:00:00Z",
			},
		})
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		githubRepositoryListMappingsConfigKey: "{}",
	}, nil)
	organization := productivity.NewOrganizationService(fixture.organization, fixedClock{})

	item, err := organization.CreateItem(context.Background(), "development@local", "dev", productivity.Item{
		Type: "task", Title: "Bug", Description: "Description source", Status: "In progress",
	})
	if err != nil {
		t.Fatal(err)
	}

	createdAt := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	link, err := github.NewIssueLink(
		"development@local", "projets", item.ID, fixture.connectorID, "acme/girdra", 7,
		"I_7", "Bug", "https://github.test/7", "open", createdAt,
	)
	if err != nil {
		t.Fatal(err)
	}

	link.SourceUpdatedAt = createdAt
	if err := fixture.issueLinks.Create(context.Background(), link); err != nil {
		t.Fatal(err)
	}

	fixture.post(t, "sync-issues")

	finished := fixture.waitFinished(t)
	if finished.Status != githubSyncSucceeded || finished.IssuesCreated != 0 ||
		finished.IssuesUpdated != 1 || finished.IssuesSkipped != 1 {
		t.Fatalf("sync without list mapping = %#v", finished)
	}

	if len(fixture.issueLinks.values) != 1 || fixture.issueLinks.values[0].ID != link.ID ||
		fixture.organization.items[item.ID].Status != "Closed" ||
		fixture.organization.items[item.ID].GitHubIssueSourceVersion != fixture.issueLinks.values[0].Version {
		t.Fatalf(
			"linked card was not updated or an unlinked card was created: %#v %#v",
			fixture.issueLinks.values,
			fixture.organization.items,
		)
	}
}

func TestGitHubIssueSyncLeavesIssueOwnedByAnotherConnectorUntouched(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/girdra/issues" {
			http.NotFound(w, r)

			return
		}

		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"number": 7, "node_id": "I_7", "title": "Updated", "body": "Updated body",
			"html_url": "https://github.test/7", "state": "closed",
			"created_at": "2026-11-01T10:00:00Z", "updated_at": "2026-11-02T12:00:00Z",
		}})
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)
	organization := productivity.NewOrganizationService(fixture.organization, fixedClock{})

	item, err := organization.CreateItem(context.Background(), "development@local", "dev", productivity.Item{
		Type: "task", Title: "Original", Description: "Original body", Status: "In progress",
	})
	if err != nil {
		t.Fatal(err)
	}

	link, err := github.NewIssueLink(
		"development@local", "projets", item.ID, "another-connector", "acme/girdra", 7,
		"I_7", "Original", "https://github.test/7", "open", fixedClock{}.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := fixture.issueLinks.Create(context.Background(), link); err != nil {
		t.Fatal(err)
	}

	fixture.post(t, "sync-issues")

	finished := fixture.waitFinished(t)
	if finished.IssuesUpdated != 0 || finished.IssuesSkipped != 1 || finished.IssuesCreated != 0 {
		t.Fatalf("other connector sync counters = %#v", finished)
	}

	stored := fixture.organization.items[item.ID]
	if stored.Title != "Original" || stored.Description != "Original body" || stored.Status != "In progress" ||
		fixture.issueLinks.values[0].ConnectorID != "another-connector" {
		t.Fatalf(
			"issue owned by another connector was changed: item=%#v link=%#v",
			stored,
			fixture.issueLinks.values[0],
		)
	}
}

func TestGitHubIssueSyncDoesNotPersistProjectedResourceFields(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/girdra/issues" {
			http.NotFound(w, r)

			return
		}

		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"number": 7, "node_id": "I_7", "title": "GitHub title", "body": "GitHub body",
			"html_url": "https://github.test/7", "state": "closed",
			"created_at": "2026-11-01T10:00:00Z", "updated_at": "2026-11-02T12:00:00Z",
		}})
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)
	dueAt := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	organization := productivity.NewOrganizationService(fixture.organization, fixedClock{})

	item, err := organization.CreateItem(context.Background(), "development@local", "dev", productivity.Item{
		Type: "task", Title: "Source title", Description: "Source body", Status: "In progress",
		DueAt: &dueAt, Resource: &productivity.ResourceRef{Domain: "follow_up_list", ID: "source-item"},
	})
	if err != nil {
		t.Fatal(err)
	}

	link, err := github.NewIssueLink(
		"development@local", "projets", item.ID, fixture.connectorID, "acme/girdra", 7,
		"I_7", "Source title", "https://github.test/7", "open", fixedClock{}.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}

	link.SourceUpdatedAt = time.Date(2026, 11, 2, 11, 0, 0, 0, time.UTC)
	if err := fixture.issueLinks.Create(context.Background(), link); err != nil {
		t.Fatal(err)
	}

	fixture.post(t, "sync-issues")

	finished := fixture.waitFinished(t)
	if finished.IssuesUpdated != 1 || finished.IssuesSkipped != 0 {
		t.Fatalf("resource sync counters = %#v", finished)
	}

	stored := fixture.organization.items[item.ID]
	if stored.Title != "Source title" || stored.Description != "Source body" || stored.Status != "In progress" ||
		stored.DueAt == nil || !stored.DueAt.Equal(dueAt) || stored.Version != item.Version {
		t.Fatalf("source-projected fields were persisted from GitHub: %#v", stored)
	}
}

func TestGitHubIssueSyncRejectsUnplacedPersonalListBeforeCreatingCard(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)
	list := fixture.organization.lists["dev"]
	list.SpaceID = ""

	err := fixture.handler.createGitHubIssueCard(
		context.Background(),
		"development@local",
		fixture.connectors.values[0],
		"acme/girdra",
		list,
		defaultGitHubIssueStatusMapping(list),
		platformgithub.Issue{Number: 10, NodeID: "I_10", Title: "Unplaced", State: "open"},
	)
	if err == nil {
		t.Fatal("GitHub card was created from a list without an owning space")
	}

	if len(fixture.organization.items) != 0 || len(fixture.issueLinks.values) != 0 {
		t.Fatalf("unplaced list left an orphan card or link: items=%v links=%v",
			fixture.organization.items, fixture.issueLinks.values)
	}
}

func TestGitHubIssueSyncDoesNotRepeatReuseTaskRecurrenceForSameSource(t *testing.T) {
	createdAt := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)

	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/girdra/issues":
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"number": 7, "node_id": "I_7", "title": "Recurring issue", "body": "Done remotely",
				"html_url": "https://github.test/7", "state": "closed",
				"created_at": createdAt, "updated_at": updatedAt,
			}})
		case "/repos/acme/girdra/pulls":
			_ = json.NewEncoder(w).Encode([]map[string]any{})
		default:
			http.NotFound(w, r)
		}
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		githubRepositoryStatusMappingsConfigKey: `{"acme/girdra":{"open":"default:doing","closed":"default:done"}}`,
	}, nil)
	organization := productivity.NewOrganizationService(fixture.organization, fixedClock{})
	dueAt := createdAt.Add(24 * time.Hour)

	item, err := organization.CreateItem(context.Background(), "development@local", "dev", productivity.Item{
		Type: "task", Title: "Recurring issue", Description: "Old body", Status: "In progress", DueAt: &dueAt,
	})
	if err != nil {
		t.Fatal(err)
	}

	rules := &recurrenceHTTPRules{rules: map[string]recurrence.Rule{}}

	rule := recurrence.Rule{
		ID: "rule-1", OwnerID: "development@local", WorkspaceID: "projets", Target: recurrence.Task,
		TargetID: item.ID, ItemID: item.ID, ListID: "dev", Title: item.Title, Timezone: "UTC",
		Strategy: recurrence.ReuseTask, NextStatus: "In progress", Frequency: recurrence.Daily,
		Interval: 1, StartAt: dueAt, Version: 1,
	}
	if err := rule.Validate(); err != nil {
		t.Fatal(err)
	}

	rules.rules[rule.ID] = rule
	recurrences := recurrence.NewService(rules, recurrenceHTTPOccurrences{}, fixedClock{})
	fixture.handler.itemCompletion = itemcompletion.New(organization, recurrences, fixedClock{})

	link, err := github.NewIssueLink(
		"development@local", "projets", item.ID, fixture.connectorID, "acme/girdra", 7,
		"I_7", item.Title, "https://github.test/7", "open", createdAt,
	)
	if err != nil {
		t.Fatal(err)
	}

	link.SourceUpdatedAt = createdAt
	if err := fixture.issueLinks.Create(context.Background(), link); err != nil {
		t.Fatal(err)
	}

	fixture.post(t, "sync-issues")

	first := fixture.waitFinished(t)
	if first.IssuesUpdated != 1 {
		t.Fatalf("first sync = %#v", first)
	}

	firstItem := fixture.organization.items[item.ID]

	firstRule := rules.rules[rule.ID]
	if firstItem.Status != "In progress" || firstItem.GitHubIssueProjectedStatus != "Closed" {
		t.Fatalf("first recurrence projection = item=%+v rule=%+v", firstItem, firstRule)
	}

	fixture.post(t, "sync-issues")
	second := fixture.waitFinished(t)

	secondItem := fixture.organization.items[item.ID]
	if second.IssuesUpdated != 0 || second.IssuesSkipped != 1 ||
		secondItem.Status != "In progress" || secondItem.DueAt == nil || firstItem.DueAt == nil ||
		!secondItem.DueAt.Equal(*firstItem.DueAt) {
		t.Fatalf("unchanged source repeated recurrence: run=%+v item=%+v rule=%+v",
			second, secondItem, rules.rules[rule.ID])
	}
}

func TestGitHubIssueSyncDoesNotApplyCardBuiltFromStaleLinkVersion(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)
	organization := productivity.NewOrganizationService(fixture.organization, fixedClock{})

	item, err := organization.CreateItem(context.Background(), "development@local", "dev", productivity.Item{
		Type: "task", Title: "Current card", Description: "Current body", Status: "In progress",
	})
	if err != nil {
		t.Fatal(err)
	}

	createdAt := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	link, err := github.NewIssueLink(
		"development@local", "projets", item.ID, fixture.connectorID, "acme/girdra", 7,
		"I_7", "Original", "https://github.test/7", "open", createdAt,
	)
	if err != nil {
		t.Fatal(err)
	}

	link.SourceCreatedAt = createdAt

	link.SourceUpdatedAt = createdAt.Add(time.Hour)
	if err := fixture.issueLinks.Create(context.Background(), link); err != nil {
		t.Fatal(err)
	}

	latestIssue := platformgithub.Issue{
		Number: 7, NodeID: "I_7", Title: "Latest source", Body: "Latest body",
		HTMLURL: "https://github.test/7", State: "closed", CreatedAt: createdAt,
		UpdatedAt: createdAt.Add(3 * time.Hour),
	}
	if _, changed, err := fixture.handler.githubIssueLinks.UpdateSource(
		context.Background(), link.Version, issueLinkSource(link, latestIssue),
	); err != nil || !changed {
		t.Fatalf("latest snapshot update: changed=%v err=%v", changed, err)
	}

	staleIssue := platformgithub.Issue{
		Number: 7, NodeID: "I_7", Title: "Stale source", Body: "Stale body",
		HTMLURL: "https://github.test/7", State: "open", CreatedAt: createdAt,
		UpdatedAt: createdAt.Add(2 * time.Hour),
	}
	list := fixture.organization.lists["dev"]

	updated, err := fixture.handler.updateLinkedGitHubIssue(
		context.Background(), "development@local", &list, githubIssueStatusMapping{}, false, link, staleIssue,
	)
	if err != nil || updated {
		t.Fatalf("stale card projection: updated=%v err=%v", updated, err)
	}

	stored := fixture.organization.items[item.ID]
	if stored.Title != "Current card" || stored.Description != "Current body" || stored.Status != "In progress" {
		t.Fatalf("stale link persisted over a recent source: %#v", stored)
	}
}

func TestGitHubConnectorRefreshesExpiredUserToken(t *testing.T) {
	var issueAuthorization atomic.Value

	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			if err := r.ParseForm(); err != nil || r.Form.Get("refresh_token") != "old-refresh" {
				http.Error(w, "bad refresh", http.StatusBadRequest)

				return
			}

			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "fresh", "refresh_token": "new-refresh", "expires_in": 28800,
			})
		case "/repos/acme/girdra/issues":
			issueAuthorization.Store(r.Header.Get("Authorization"))

			_ = json.NewEncoder(w).Encode([]map[string]any{})
		default:
			http.NotFound(w, r)
		}
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(
		t,
		gitHub,
		map[string]string{githubAccessExpiresAtConfig: "2026-01-01T00:00:00Z"},
		map[string]string{"refreshToken": "old-refresh"},
	)

	fixture.post(t, "sync-issues")

	if finished := fixture.waitFinished(t); finished.Status != githubSyncSucceeded {
		t.Fatalf("finished run = %#v", finished)
	}

	if issueAuthorization.Load() != "Bearer fresh" {
		t.Fatalf("GitHub called with %v", issueAuthorization.Load())
	}

	saved := fixture.connectors.values[0]
	if saved.Secrets["accessToken"] != "fresh" || saved.Secrets["refreshToken"] != "new-refresh" ||
		saved.Config[githubAccessExpiresAtConfig] == "" ||
		saved.Config[githubAccessExpiresAtConfig] == "2026-01-01T00:00:00Z" {
		t.Fatalf("connector was not updated with the renewed token: %#v", saved.Config)
	}
}

func TestGitHubConnectorWithoutRefreshTokenAsksForReconnection(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(
		t,
		gitHub,
		map[string]string{githubAccessExpiresAtConfig: "2026-01-01T00:00:00Z"},
		nil,
	)

	response, err := http.Post(
		fixture.server.URL+"/api/v1/connectors/"+fixture.connectorID+"/github/reconcile",
		"application/json",
		strings.NewReader(`{}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	var problem struct {
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(response.Body).Decode(&problem); err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusUnprocessableEntity ||
		!strings.Contains(problem.Detail, "Reconnect the GitHub connector") {
		t.Fatalf("status = %d, detail = %q", response.StatusCode, problem.Detail)
	}
}

func TestGitHubReconnectionKeepsInstallationRepositoriesAndMappings(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "renewed", "refresh_token": "refresh", "expires_in": 28800,
			})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "login": "Acme"})
		case "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"installations": []map[string]any{{"id": 42, "account": map[string]string{"login": "Acme"}}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{"accountLogin": "Acme"}, nil)

	state, encoded, err := github.NewOAuthState(
		"a secret long enough for secure session cookies",
		"development@local", fixture.connectorID, "", "/settings/connectors", time.Now().UTC(),
	)
	if err != nil {
		t.Fatal(err)
	}

	request, err := http.NewRequest(
		http.MethodGet,
		fixture.server.URL+"/api/github/callback?code=code&state="+encoded,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	request.AddCookie(&http.Cookie{
		Name: githubOAuthStateCookie, Value: state.Nonce, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusFound ||
		!strings.Contains(response.Header.Get("Location"), "github=reconnected") {
		t.Fatalf("status = %d, location = %q", response.StatusCode, response.Header.Get("Location"))
	}

	saved := fixture.connectors.values[0]
	if saved.Status != connector.StatusActive || saved.Config["installationId"] != "42" ||
		saved.Config["repositories"] != "Acme/girdra" ||
		saved.Config["repositoryListMappings"] != `{"acme/girdra":"dev"}` ||
		saved.Secrets["accessToken"] != "renewed" || saved.Secrets["refreshToken"] != "refresh" {
		t.Fatalf("reconnection reset the connector: status=%s config=%v", saved.Status, saved.Config)
	}
}
