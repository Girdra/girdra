package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
)

func getGitHubActionsOverview(t *testing.T, fixture githubSyncFixture, query string) githubActionsOverviewDTO {
	t.Helper()

	response, err := http.Get(
		fixture.server.URL + "/api/v1/connectors/" + fixture.connectorID + "/github/actions/overview?" + query,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("overview status = %d", response.StatusCode)
	}

	var value githubActionsOverviewDTO
	if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
		t.Fatal(err)
	}

	return value
}

func TestGitHubActionsOverviewShowsCurrentRunProgressAndLatestRun(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")

		switch request.URL.Path {
		case "/repos/acme/girdra/actions/workflows":
			_, _ = writer.Write(
				[]byte(
					`{"workflows":[{"id":1,"name":"CI","path":".github/workflows/ci.yml","state":"active"},{"id":2,"name":"Coverage","path":".github/workflows/coverage.yml","state":"active"}]}`,
				),
			)
		case "/repos/acme/girdra/actions/runs":
			_, _ = writer.Write([]byte(`{"workflow_runs":[
				{"id":12,"workflow_id":1,"name":"CI","run_number":12,"event":"push","head_branch":"main","status":"in_progress","html_url":"https://github.com/Acme/girdra/actions/runs/12","created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T10:01:00Z","run_started_at":"2026-11-26T10:00:05Z"},
				{"id":11,"workflow_id":2,"name":"Coverage","run_number":17,"event":"schedule","head_branch":"main","status":"completed","conclusion":"success","html_url":"https://github.com/Acme/girdra/actions/runs/11","created_at":"2026-11-25T03:00:00Z","updated_at":"2026-11-25T03:05:00Z"}
			]}`))
		case "/repos/acme/girdra/actions/runs/12/jobs":
			_, _ = writer.Write(
				[]byte(
					`{"jobs":[{"id":1,"run_id":12,"run_attempt":1,"name":"lint","status":"completed","steps":[{"name":"a","status":"completed"}]},{"id":2,"run_id":12,"run_attempt":1,"name":"test","status":"in_progress","steps":[{"name":"go test","status":"in_progress"}]}]}`,
				),
			)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)

	value := getGitHubActionsOverview(t, fixture, "repository=Acme%2Fgirdra&listId=dev")
	if value.Source != githubOverviewSourceLocal || len(value.Workflows) != 2 || value.Workflows[1].Name != "Coverage" {
		t.Fatalf("overview = %+v", value)
	}

	if value.Current == nil || value.Current.ID != 12 || value.Current.StartedAt != "2026-11-26T10:00:05Z" {
		t.Fatalf("current = %+v", value.Current)
	}

	if value.Progress == nil || value.Progress.CompletedJobs != 1 || value.Progress.TotalJobs != 2 ||
		value.Progress.CompletedSteps != 1 || value.Progress.TotalSteps != 2 || value.Progress.CurrentStep != "go test" {
		t.Fatalf("progress = %+v", value.Progress)
	}

	if value.Latest == nil || value.Latest.ID != 11 || value.Latest.WorkflowID != 2 || value.Next != nil {
		t.Fatalf("latest = %+v next = %+v", value.Latest, value.Next)
	}
}

func TestGitHubActionsOverviewReadsPinnedWorkflowSchedule(t *testing.T) {
	workflowFile := base64.StdEncoding.EncodeToString([]byte("on:\n  schedule:\n    - cron: '0 3 * * *'\n"))

	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")

		switch request.URL.Path {
		case "/repos/acme/girdra/actions/workflows":
			_, _ = writer.Write(
				[]byte(
					`{"workflows":[{"id":2,"name":"Coverage","path":".github/workflows/coverage.yml","state":"active"}]}`,
				),
			)
		case "/repos/acme/girdra/actions/runs":
			_, _ = writer.Write(
				[]byte(
					`{"workflow_runs":[{"id":11,"workflow_id":2,"name":"Coverage","run_number":17,"event":"schedule","status":"completed","conclusion":"success","html_url":"https://github.com/Acme/girdra/actions/runs/11","created_at":"2026-11-25T03:00:00Z","updated_at":"2026-11-25T03:05:00Z"}]}`,
				),
			)
		case "/repos/acme/girdra/contents/.github/workflows/coverage.yml":
			_, _ = writer.Write([]byte(`{"encoding":"base64","content":"` + workflowFile + `"}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)

	value := getGitHubActionsOverview(t, fixture, "repository=Acme%2Fgirdra&listId=dev&workflowId=2")
	if value.WorkflowID != 2 || value.Current != nil || value.Latest == nil || value.Latest.ID != 11 {
		t.Fatalf("overview = %+v", value)
	}

	if value.Next == nil || value.Next.Cron != "0 3 * * *" || value.Next.Estimated ||
		value.Next.WorkflowName != "Coverage" {
		t.Fatalf("next = %+v", value.Next)
	}

	at, err := time.Parse(time.RFC3339, value.Next.At)
	if err != nil || at.Hour() != 3 || at.Minute() != 0 || !at.After(time.Now().UTC()) {
		t.Fatalf("next at = %q (%v)", value.Next.At, err)
	}
}

func TestGitHubActionsOverviewFallsBackToWebhooksWhenGitHubFails(t *testing.T) {
	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)
	fixture.handler.githubEvents = &memoryActionsWebhookEvents{values: []github.WebhookEvent{
		{
			OwnerID:      "development@local",
			Event:        "workflow_run",
			Repository:   "Acme/girdra",
			ConnectorIDs: []string{fixture.connectorID},
			Payload: []byte(
				`{"repository":{"full_name":"Acme/girdra"},"workflow_run":{"id":42,"workflow_id":7,"name":"CI","run_number":7,"status":"in_progress","html_url":"https://github.com/Acme/girdra/actions/runs/42","created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T10:00:00Z"}}`,
			),
		},
		{
			OwnerID:      "development@local",
			Event:        "workflow_run",
			Repository:   "Acme/girdra",
			ConnectorIDs: []string{fixture.connectorID},
			Payload: []byte(
				`{"repository":{"full_name":"Acme/girdra"},"workflow_run":{"id":41,"workflow_id":7,"name":"CI","run_number":6,"status":"completed","conclusion":"failure","html_url":"https://github.com/Acme/girdra/actions/runs/41","created_at":"2026-11-25T10:00:00Z","updated_at":"2026-11-26T11:00:00Z"}}`,
			),
		},
	}}

	value := getGitHubActionsOverview(t, fixture, "repository=Acme%2Fgirdra&listId=dev")
	if value.Source != githubOverviewSourceWebhooks || value.Warning == "" ||
		len(value.Workflows) != 1 || value.Workflows[0].ID != 7 {
		t.Fatalf("overview = %+v", value)
	}

	if value.Current == nil || value.Current.ID != 42 || value.Latest == nil || value.Latest.ID != 41 {
		t.Fatalf("current = %+v latest = %+v", value.Current, value.Latest)
	}
}
