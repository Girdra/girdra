package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/live"
)

func TestWorkflowWebhookNotifiesOwnerAfterProjection(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)
	fixture.handler.liveHub = live.NewHub(10, 10)

	sub := fixture.handler.liveHub.Subscribe("development@local")
	defer sub.Close()

	applyWebhook(
		t,
		fixture,
		"workflow_run",
		`{"action":"in_progress","repository":{"full_name":"Acme/girdra"},"workflow_run":{"id":12,"workflow_id":1,"name":"CI","run_number":12,"status":"in_progress","html_url":"https://github.com/Acme/girdra/actions/runs/12","updated_at":"2026-11-26T10:01:00Z"}}`,
	)

	if fixture.actions.runs[12].Status != "in_progress" {
		t.Fatal("workflow run not projected")
	}

	select {
	case event := <-sub.Events:
		if event.Resource != "github" || event.OwnerID != "development@local" {
			t.Fatalf("unexpected event: %+v", event)
		}
	default:
		t.Fatal("missing GitHub invalidation")
	}
}

// memoryGitHubActions mirrors the conditional writes of the Mongo store.
type memoryGitHubActions struct {
	mu        sync.Mutex
	runs      map[int64]github.ActionRun
	jobs      map[int64]github.ActionJob
	checks    map[int64]github.CheckRun
	workflows map[string]github.ActionWorkflows
}

func newMemoryGitHubActions() *memoryGitHubActions {
	return &memoryGitHubActions{
		runs: map[int64]github.ActionRun{}, jobs: map[int64]github.ActionJob{},
		checks: map[int64]github.CheckRun{}, workflows: map[string]github.ActionWorkflows{},
	}
}

func (m *memoryGitHubActions) SaveRun(_ context.Context, _ string, run github.ActionRun) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if current, ok := m.runs[run.ID]; ok && current.UpdatedAt.After(run.UpdatedAt) {
		return nil
	}

	m.runs[run.ID] = run

	return nil
}

func (m *memoryGitHubActions) SaveJob(_ context.Context, _ string, job github.ActionJob) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if current, ok := m.jobs[job.ID]; ok && github.StatusRank(current.Status) > github.StatusRank(job.Status) {
		return nil
	}

	m.jobs[job.ID] = job

	return nil
}

func (m *memoryGitHubActions) SaveCheckRun(_ context.Context, _ string, check github.CheckRun) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if current, ok := m.checks[check.ID]; ok && github.StatusRank(current.Status) > github.StatusRank(check.Status) {
		return nil
	}

	m.checks[check.ID] = check

	return nil
}

func (m *memoryGitHubActions) SaveWorkflows(_ context.Context, _ string, value github.ActionWorkflows) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.workflows[strings.ToLower(value.Repository)] = value

	return nil
}

func (m *memoryGitHubActions) ListRuns(
	_ context.Context,
	_, repository string,
	workflowID int64,
	limit int,
) ([]github.ActionRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	result := make([]github.ActionRun, 0)

	for _, run := range m.runs {
		if strings.EqualFold(run.Repository, repository) && (workflowID == 0 || run.WorkflowID == workflowID) {
			result = append(result, run)
		}
	}

	slices.SortFunc(result, func(left, right github.ActionRun) int { return right.CreatedAt.Compare(left.CreatedAt) })

	if len(result) > limit {
		result = result[:limit]
	}

	return result, nil
}

func (m *memoryGitHubActions) ListJobs(_ context.Context, _ string, runID int64) ([]github.ActionJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	result := make([]github.ActionJob, 0)

	for _, job := range m.jobs {
		if job.RunID == runID {
			result = append(result, job)
		}
	}

	slices.SortFunc(result, func(left, right github.ActionJob) int { return int(left.ID - right.ID) })

	return result, nil
}

func (m *memoryGitHubActions) GetWorkflows(_ context.Context, _, repository string) (github.ActionWorkflows, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if value, ok := m.workflows[strings.ToLower(repository)]; ok {
		return value, nil
	}

	return github.ActionWorkflows{Repository: repository}, nil
}

func (m *memoryGitHubActions) ListCheckRuns(
	_ context.Context,
	_, repository, headSHA string,
) ([]github.CheckRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	result := make([]github.CheckRun, 0)

	for _, check := range m.checks {
		if strings.EqualFold(check.Repository, repository) && check.HeadSHA == headSHA {
			result = append(result, check)
		}
	}

	return result, nil
}

func webhook(fixture githubSyncFixture, event, payload string) github.WebhookEvent {
	return github.WebhookEvent{
		OwnerID: "development@local", DeliveryID: event + "-delivery", Event: event,
		InstallationID: "42", Repository: "Acme/girdra", ConnectorIDs: []string{fixture.connectorID},
		Payload: []byte(payload), Status: github.WebhookProcessing, ReceivedAt: time.Now().UTC(),
	}
}

func applyWebhook(t *testing.T, fixture githubSyncFixture, event, payload string) {
	t.Helper()

	if err := fixture.handler.ApplyGitHubWebhook(context.Background(), webhook(fixture, event, payload)); err != nil {
		t.Fatalf("apply %s: %v", event, err)
	}
}

func TestGitHubWebhooksFeedTheLocalActionsOverview(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)
	if err := fixture.actions.SaveWorkflows(context.Background(), "development@local", github.ActionWorkflows{
		Repository: "acme/girdra", SyncedAt: time.Now().UTC(),
		Workflows: []github.ActionWorkflow{{ID: 1, Name: "CI", State: "active", SchedulesKnown: true}},
	}); err != nil {
		t.Fatal(err)
	}

	applyWebhook(
		t,
		fixture,
		"workflow_run",
		`{"action":"in_progress","repository":{"full_name":"Acme/girdra"},"workflow_run":{"id":12,"workflow_id":1,"name":"CI","run_number":12,"run_attempt":1,"event":"push","head_branch":"main","status":"in_progress","html_url":"https://github.com/Acme/girdra/actions/runs/12","created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T10:01:00Z"}}`,
	)
	applyWebhook(
		t,
		fixture,
		"workflow_job",
		`{"action":"completed","repository":{"full_name":"Acme/girdra"},"workflow_job":{"id":100,"run_id":12,"run_attempt":1,"name":"lint","status":"completed","conclusion":"success","html_url":"https://github.com/Acme/girdra/actions/runs/12/job/100","steps":[{"name":"a","status":"completed"}]}}`,
	)
	applyWebhook(
		t,
		fixture,
		"workflow_job",
		`{"action":"in_progress","repository":{"full_name":"Acme/girdra"},"workflow_job":{"id":101,"run_id":12,"run_attempt":1,"name":"test","status":"in_progress","steps":[{"name":"go test","status":"in_progress"}]}}`,
	)
	// An older delivery of a completed job never brings it back to queued.
	applyWebhook(
		t,
		fixture,
		"workflow_job",
		`{"action":"queued","repository":{"full_name":"Acme/girdra"},"workflow_job":{"id":100,"run_id":12,"run_attempt":1,"name":"lint","status":"queued"}}`,
	)

	value := getGitHubActionsOverview(t, fixture, "repository=Acme%2Fgirdra&listId=dev")
	if value.Source != githubOverviewSourceLocal || value.Current == nil || value.Current.ID != 12 {
		t.Fatalf("overview = %+v", value)
	}

	if value.Progress == nil || value.Progress.CompletedJobs != 1 || value.Progress.TotalJobs != 2 ||
		value.Progress.CurrentStep != "go test" {
		t.Fatalf("progress = %+v", value.Progress)
	}

	applyWebhook(
		t,
		fixture,
		"workflow_run",
		`{"action":"completed","repository":{"full_name":"Acme/girdra"},"workflow_run":{"id":12,"workflow_id":1,"name":"CI","run_number":12,"run_attempt":1,"event":"push","head_branch":"main","status":"completed","conclusion":"failure","html_url":"https://github.com/Acme/girdra/actions/runs/12","created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T10:09:00Z"}}`,
	)

	value = getGitHubActionsOverview(t, fixture, "repository=Acme%2Fgirdra&listId=dev")
	if value.Current != nil || value.Latest == nil || value.Latest.Conclusion != "failure" {
		t.Fatalf("overview after completion = %+v", value)
	}
}

func TestGitHubActionsOverviewReadsGitHubOnceThenLocally(t *testing.T) {
	calls := map[string]int{}

	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls[request.URL.Path]++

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
		default:
			// contents: read not granted.
			writer.WriteHeader(http.StatusForbidden)
		}
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)

	first := getGitHubActionsOverview(t, fixture, "repository=Acme%2Fgirdra&listId=dev")
	second := getGitHubActionsOverview(t, fixture, "repository=Acme%2Fgirdra&listId=dev")

	if first.Source != githubOverviewSourceLocal || first.SyncedAt == "" || len(first.Workflows) != 1 ||
		first.Latest == nil || first.Latest.ID != 11 {
		t.Fatalf("first = %+v", first)
	}

	if second.Latest == nil || second.Latest.ID != 11 || calls["/repos/acme/girdra/actions/runs"] != 1 {
		t.Fatalf("second = %+v calls = %v", second, calls)
	}
}

func TestGitHubCheckRunWebhookProjectsPullRequestChecks(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)

	applyWebhook(
		t,
		fixture,
		"pull_request",
		`{"action":"opened","repository":{"full_name":"Acme/girdra"},"pull_request":{"number":7,"node_id":"PR_7","title":"Ajout","html_url":"https://github.com/Acme/girdra/pull/7","state":"open","user":{"login":"Acme"},"base":{"ref":"main"},"head":{"ref":"feature","sha":"abc"},"created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T10:00:00Z"}}`,
	)
	applyWebhook(
		t,
		fixture,
		"check_run",
		`{"action":"completed","repository":{"full_name":"Acme/girdra"},"check_run":{"id":5,"head_sha":"abc","name":"test","status":"completed","conclusion":"failure"}}`,
	)
	applyWebhook(
		t,
		fixture,
		"pull_request_review",
		`{"action":"submitted","repository":{"full_name":"Acme/girdra"},"review":{"state":"approved"},"pull_request":{"number":7}}`,
	)

	values, err := fixture.pulls.List(context.Background(), "development@local", "projets", github.PullRequestFilter{})
	if err != nil || len(values) != 1 {
		t.Fatalf("pulls = %+v err = %v", values, err)
	}

	if values[0].ChecksState != "failure" || values[0].ReviewState != "approved" || values[0].HeadSHA != "abc" {
		t.Fatalf("pull = %+v", values[0])
	}

	// An older delivery of the same Pull Request is ignored.
	applyWebhook(
		t,
		fixture,
		"pull_request",
		`{"action":"opened","repository":{"full_name":"Acme/girdra"},"pull_request":{"number":7,"node_id":"PR_7","title":"Ancien titre","html_url":"https://github.com/Acme/girdra/pull/7","state":"open","user":{"login":"Acme"},"base":{"ref":"main"},"head":{"ref":"feature","sha":"abc"},"created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T09:00:00Z"}}`,
	)

	values, _ = fixture.pulls.List(context.Background(), "development@local", "projets", github.PullRequestFilter{})
	if values[0].Title != "Ajout" {
		t.Fatalf("title = %q", values[0].Title)
	}
}

func TestGitHubIssueWebhookCreatesThenUpdatesTheCard(t *testing.T) {
	gitHub := httptest.NewServer(http.NotFoundHandler())
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, nil, nil)

	applyWebhook(
		t,
		fixture,
		"issues",
		`{"action":"opened","repository":{"full_name":"Acme/girdra"},"issue":{"number":3,"node_id":"I_3","title":"Fuite","body":"Under the sink","state":"open","html_url":"https://github.com/Acme/girdra/issues/3","created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T10:00:00Z","user":{"login":"Acme"}}}`,
	)

	link, err := fixture.issueLinks.GetByIssue(context.Background(), "development@local", "acme/girdra", 3)
	if err != nil {
		t.Fatalf("link: %v", err)
	}

	applyWebhook(
		t,
		fixture,
		"issues",
		`{"action":"closed","repository":{"full_name":"Acme/girdra"},"issue":{"number":3,"node_id":"I_3","title":"Leak fixed","body":"Under the sink","state":"closed","html_url":"https://github.com/Acme/girdra/issues/3","created_at":"2026-11-26T10:00:00Z","updated_at":"2026-11-26T11:00:00Z","user":{"login":"Acme"}}}`,
	)

	item := fixture.organization.items[link.ItemID]
	if item.Title != "Leak fixed" || item.Status != "Closed" {
		t.Fatalf("item = %+v", item)
	}
}
