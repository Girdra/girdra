package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

type memoryLatestWebhookEvents struct {
	memoryActionsWebhookEvents
}

func (r *memoryLatestWebhookEvents) LatestByRepository(
	_ context.Context,
	_, _ string,
	repositories []string,
) (map[string]github.WebhookEvent, error) {
	result := map[string]github.WebhookEvent{}

	for _, repository := range repositories {
		for _, event := range r.values {
			if strings.EqualFold(event.Repository, repository) &&
				event.ReceivedAt.After(result[repository].ReceivedAt) {
				result[repository] = event
			}
		}
	}

	return result, nil
}

func requestGitHubMappings(t *testing.T, fixture githubSyncFixture, method, body string) (int, []byte) {
	t.Helper()

	request, err := http.NewRequest(
		method,
		fixture.server.URL+"/api/v1/connectors/"+fixture.connectorID+"/github/list-mappings",
		strings.NewReader(body),
	)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response.StatusCode, content
}

func TestGitHubListMappingSavesOneRepositoryWithoutTouchingTheOthers(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	// The list of acme/broken no longer exists: it must not block the others.
	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{
		"repositories":                                  "Acme/girdra,Acme/broken",
		"repositoryListMappings":                        `{"acme/broken":"removed-list"}`,
		githubRepositoryStatusMappingsConfigKey:         `{"acme/broken":{"open":"a","closed":"b"}}`,
		githubRepositoryWorkflowStatusMappingsConfigKey: `{"acme/broken":[{"workflowIds":[7],"sourceStatusIds":["a"],"targetStatusId":"b"}]}`,
	}, nil)
	list := fixture.organization.lists["dev"]
	list.Statuses = []productivity.ListStatus{
		{ID: "todo", Name: "To do", Group: productivity.StatusActive},
		{ID: "done", Name: "Done", Group: productivity.StatusDone},
	}
	fixture.organization.lists["dev"] = list

	status, body := requestGitHubMappings(t, fixture, http.MethodPut, `{
		"version":1,
		"repository":"Acme/girdra",
		"mappings":{"Acme/girdra":"dev"},
		"statusMappings":{"Acme/girdra":{"open":"todo","closed":"done"}},
		"workflowRules":{"Acme/girdra":[]}
	}`)
	if status != http.StatusOK {
		t.Fatalf("save = %d: %s", status, body)
	}

	config := fixture.connectors.values[0].Config

	mappings, err := decodeGitHubListMappings(config[githubRepositoryListMappingsConfigKey])
	if err != nil || mappings["acme/girdra"] != "dev" || mappings["acme/broken"] != "removed-list" {
		t.Fatalf("saved lists = %v err = %v", mappings, err)
	}

	statuses, err := decodeGitHubStatusMappings(config[githubRepositoryStatusMappingsConfigKey])
	if err != nil || statuses["acme/girdra"].Open != "todo" || statuses["acme/broken"].Closed != "b" {
		t.Fatalf("saved statuses = %v err = %v", statuses, err)
	}

	rules, err := decodeGitHubWorkflowStatusMappings(config[githubRepositoryWorkflowStatusMappingsConfigKey])
	if err != nil || len(rules["acme/broken"]) != 1 {
		t.Fatalf("saved rules = %v err = %v", rules, err)
	}

	status, body = requestGitHubMappings(t, fixture, http.MethodPut,
		`{"version":2,"repository":"acme/girdra","mappings":{"acme/girdra":""}}`)
	if status != http.StatusOK {
		t.Fatalf("unlink = %d: %s", status, body)
	}

	mappings, err = decodeGitHubListMappings(
		fixture.connectors.values[0].Config[githubRepositoryListMappingsConfigKey],
	)
	if err != nil || len(mappings) != 1 || mappings["acme/broken"] != "removed-list" {
		t.Fatalf("lists after unlink = %v err = %v", mappings, err)
	}

	for name, invalid := range map[string]struct {
		body   string
		status int
	}{
		"repository absent from the mappings": {
			`{"version":3,"repository":"acme/girdra","mappings":{"acme/broken":""}}`, http.StatusBadRequest,
		},
		"repository not authorized": {
			`{"version":3,"repository":"acme/other","mappings":{"acme/other":"dev"}}`, http.StatusUnprocessableEntity,
		},
		"stale version": {
			`{"version":1,"repository":"acme/girdra","mappings":{"acme/girdra":"dev"}}`, http.StatusConflict,
		},
	} {
		if status, body := requestGitHubMappings(t, fixture, http.MethodPut, invalid.body); status != invalid.status {
			t.Errorf("%s = %d, want %d: %s", name, status, invalid.status, body)
		}
	}
}

func TestGitHubListMappingsReturnTheLastEventOfEachRepository(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected GitHub call %s", r.URL.Path)
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{"repositories": "Acme/girdra,Acme/silent"}, nil)
	received := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	fixture.handler.githubEvents = &memoryLatestWebhookEvents{memoryActionsWebhookEvents{values: []github.WebhookEvent{
		{
			Event:      "push",
			Repository: "Acme/girdra",
			Status:     github.WebhookProcessed,
			ReceivedAt: received.Add(-time.Hour),
		},
		{
			Event:      "issues",
			Repository: "Acme/girdra",
			Status:     github.WebhookFailed,
			LastError: message.Detail{
				Message: "unreadable list",
			},
			Payload:    []byte(`{"private":"payload"}`),
			ReceivedAt: received,
		},
	}}}

	status, body := requestGitHubMappings(t, fixture, http.MethodGet, "")
	if status != http.StatusOK || strings.Contains(string(body), "payload") {
		t.Fatalf("mappings = %d: %s", status, body)
	}

	var value struct {
		Mappings []githubListMappingDTO `json:"mappings"`
	}
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatal(err)
	}

	want := githubLastEventDTO{
		Event: "issues", Status: "failed", ReceivedAt: "2026-11-26T10:00:00Z", Error: "unreadable list",
	}
	if len(value.Mappings) != 2 || value.Mappings[0].LastEvent == nil || *value.Mappings[0].LastEvent != want ||
		value.Mappings[1].LastEvent != nil {
		t.Fatalf("last events = %s", body)
	}
}
