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

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/workflow"
	"go.uber.org/zap"
)

type workflowHTTPRepository struct {
	values     map[string]workflow.Workflow
	executions map[string]workflow.Execution
}

func newWorkflowHTTPRepository() *workflowHTTPRepository {
	return &workflowHTTPRepository{values: map[string]workflow.Workflow{}, executions: map[string]workflow.Execution{}}
}

func workflowKey(owner, workspace, id string) string { return owner + ":" + workspace + ":" + id }

func (r *workflowHTTPRepository) Get(_ context.Context, owner, workspace, id string) (workflow.Workflow, error) {
	value, ok := r.values[workflowKey(owner, workspace, id)]
	if !ok {
		return workflow.Workflow{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *workflowHTTPRepository) List(
	_ context.Context,
	owner, workspace string,
	archived bool,
) ([]workflow.Workflow, error) {
	result := []workflow.Workflow{}

	for _, value := range r.values {
		if value.OwnerID == owner && value.WorkspaceID == workspace && (value.ArchivedAt != nil) == archived {
			result = append(result, value)
		}
	}

	return result, nil
}

func (r *workflowHTTPRepository) Create(_ context.Context, value workflow.Workflow) error {
	r.values[workflowKey(value.OwnerID, value.WorkspaceID, value.ID)] = value

	return nil
}

func (r *workflowHTTPRepository) Save(_ context.Context, value workflow.Workflow, expected uint64) error {
	key := workflowKey(value.OwnerID, value.WorkspaceID, value.ID)

	current, ok := r.values[key]
	if !ok || current.Version != expected {
		return workflow.ErrConflict
	}

	r.values[key] = value

	return nil
}

func (r *workflowHTTPRepository) FindExecution(
	_ context.Context,
	owner, workspace, id, occurrence string,
) (workflow.Execution, bool, error) {
	value, ok := r.executions[workflowKey(owner, workspace, id)+":"+occurrence]

	return value, ok, nil
}

func (r *workflowHTTPRepository) SaveExecutionIfAbsent(
	_ context.Context,
	value workflow.Execution,
) (workflow.Execution, bool, error) {
	key := workflowKey(value.OwnerID, value.WorkspaceID, value.WorkflowID) + ":" + value.OccurrenceKey
	if old, ok := r.executions[key]; ok {
		return old, false, nil
	}

	r.executions[key] = value

	return value, true, nil
}

type workflowToolFunc func(context.Context, workflow.ToolRequest) (any, error)

func (f workflowToolFunc) Execute(ctx context.Context, request workflow.ToolRequest) (any, error) {
	return f(ctx, request)
}

//nolint:gocognit // A single HTTP lifecycle verifies scoped mutation and replay behavior.
func TestWorkflowHTTPContract(t *testing.T) {
	// Build the same authenticated Gin/Huma router as the organization API tests.
	cfg := config.Config{Environment: "development"}
	state := settings.RuntimeSettings{
		AuthDisabled:  true,
		SessionSecret: "a secret long enough for secure session cookies",
		Version:       1,
		UpdatedAt:     time.Now().UTC(),
	}

	runtime := settings.NewController(
		settings.NewService(&runtimeRepository{value: state}, fixedClock{}),
		auth.NewBuilder(cfg),
		zap.NewNop(),
		cfg.Environment,
	)
	if err := runtime.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	org := &organizationHTTPRepo{
		lists:  map[string]productivity.OrganizationList{},
		items:  map[string]productivity.Item{},
		fields: map[string]productivity.FieldDefinition{},
		spaces: map[string]productivity.Space{
			"space-1": {ID: "space-1", OwnerID: "development@local"},
			"space-2": {ID: "space-2", OwnerID: "development@local"},
		},
		folders: map[string]productivity.Folder{},
	}
	org.lists["list-1"] = productivity.OrganizationList{
		ID: "list-1", OwnerID: "development@local", SpaceID: "space-1", Name: "Travaux",
	}

	org.lists["list-foreign"] = productivity.OrganizationList{
		ID: "list-foreign", OwnerID: "development@local", SpaceID: "space-2", Name: "Autre espace",
	}
	if _, err := org.GetSpace(context.Background(), "development@local", "space-1"); err != nil {
		t.Fatalf("fixture space unavailable: %v", err)
	}

	repo := newWorkflowHTTPRepository()
	calls := 0
	handler := &Handler{
		settings:     runtime,
		organization: productivity.NewOrganizationService(org, fixedClock{}, organizationHTTPSourceResolver{}),
	}
	ConfigureWorkflows(
		handler,
		workflow.NewService(
			repo,
			workflow.ToolRegistryMap{
				"notify": workflowToolFunc(func(_ context.Context, req workflow.ToolRequest) (any, error) {
					calls++

					return req.Parameters["text"], nil
				}),
			},
		),
	)

	server := httptest.NewServer(NewRouter(cfg, zap.NewNop(), auth.NewManager(runtime), handler))
	defer server.Close()

	client := server.Client()
	call := func(method, path, body string) (int, []byte) {
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		req.Header.Set("Content-Type", "application/json")

		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()

		raw, _ := io.ReadAll(res.Body)

		return res.StatusCode, raw
	}
	payload := `{"workspaceId":"space-1","name":"Rappel","triggers":[{"kind":"command","source":"api","event":"run"}],"variables":[{"name":"subject","type":"string"}],"actions":[{"tool":"notify","parameters":{"text":{"type":"string","reference":"$subject"}}}],"retry":{"maxAttempts":1,"initialDelay":0,"maxDelay":0},"version":77}`

	status, raw := call(http.MethodPost, "/api/v1/workflows", payload)
	if status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, raw)
	}

	var created struct {
		ID, OwnerID, WorkspaceID string
		Version                  uint64
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}

	statusAgePayload := `{"workspaceId":"space-1","name":"Retry blocked items","triggers":[{"kind":"status_age","source":"productivity","event":"status_age","status":"In progress","days":3,"locationId":"list-1","conditions":[{"field":"type","equals":"task"}]}],"variables":[],"actions":[{"tool":"notify","parameters":{"title":{"type":"string","literal":"Reminder"},"body":{"type":"string","literal":"An item has stayed in progress."}}}],"retry":{"maxAttempts":1,"initialDelay":0,"maxDelay":0},"version":1}`

	status, raw = call(http.MethodPost, "/api/v1/workflows", statusAgePayload)
	if status != http.StatusCreated {
		t.Fatalf("create status-age workflow in its workspace: %d %s", status, raw)
	}

	foreignLocationPayload := strings.Replace(
		statusAgePayload,
		`"locationId":"list-1"`,
		`"locationId":"list-foreign"`,
		1,
	)

	status, raw = call(http.MethodPost, "/api/v1/workflows", foreignLocationPayload)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("create status-age workflow with a foreign list: %d %s", status, raw)
	}

	if created.OwnerID != "development@local" || created.WorkspaceID != "space-1" || created.Version != 1 {
		t.Fatalf("creation scope/version: %+v", created)
	}

	status, raw = call(http.MethodGet, "/api/v1/workflows?workspaceId=space-1&archived=false", "")
	if status != http.StatusOK || !strings.Contains(string(raw), created.ID) {
		t.Fatalf("scoped list: %d %s", status, raw)
	}

	if status, _ = call(http.MethodGet, "/api/v1/workflows?workspaceId=missing", ""); status != http.StatusNotFound {
		t.Fatalf("foreign workspace list status=%d", status)
	}

	body := `{"workspaceId":"space-1","name":"Updated reminder","triggers":[{"kind":"command","source":"api","event":"run"}],"variables":[{"name":"subject","type":"string"}],"actions":[{"tool":"notify","parameters":{"text":{"type":"string","reference":"$subject"}}}],"retry":{"maxAttempts":1,"initialDelay":0,"maxDelay":0},"version":1}`

	status, raw = call(http.MethodPut, "/api/v1/workflows/"+created.ID+"?workspaceId=space-1", body)
	if status != http.StatusOK || !strings.Contains(string(raw), `"version":2`) {
		t.Fatalf("update: %d %s", status, raw)
	}

	if status, _ = call(
		http.MethodPut,
		"/api/v1/workflows/"+created.ID+"?workspaceId=space-1",
		body,
	); status != http.StatusConflict {
		t.Fatalf("stale update status=%d", status)
	}

	if status, _ = call(
		http.MethodPost,
		"/api/v1/workflows/"+created.ID+"/activate?workspaceId=space-1",
		`{"version":2}`,
	); status != http.StatusOK {
		t.Fatalf("activate status=%d", status)
	}

	runPath := "/api/v1/workflows/" + created.ID + "/run?workspaceId=space-1"

	run := `{"occurrenceKey":"occ-1","variables":{"subject":{"type":"string","literal":"Bonjour"}}}`
	if status, raw = call(
		http.MethodPost,
		runPath,
		run,
	); status != http.StatusOK ||
		!strings.Contains(string(raw), "Bonjour") {
		t.Fatalf("run: %d %s", status, raw)
	}

	firstCalls := calls
	if status, _ = call(http.MethodPost, runPath, run); status != http.StatusOK || calls != firstCalls {
		t.Fatalf("replay status=%d calls=%d", status, calls)
	}

	for _, invalid := range []string{`{"occurrenceKey":"bad-vars","variables":{"subject":{"type":"number","literal":1}}}`, `{"occurrenceKey":"bad-tool","variables":{"subject":{"type":"string","literal":"x"}}}`} {
		if strings.Contains(invalid, "bad-tool") {
			value := repo.values[workflowKey("development@local", "space-1", created.ID)]
			value.Actions[0].Tool = "missing"
			repo.values[workflowKey("development@local", "space-1", created.ID)] = value
		}

		if status, _ = call(http.MethodPost, runPath, invalid); status != http.StatusUnprocessableEntity {
			t.Fatalf("invalid run status=%d", status)
		}
	}

	value := repo.values[workflowKey("development@local", "space-1", created.ID)]
	value.Actions[0].Tool = "notify"
	value.Active = false
	repo.values[workflowKey("development@local", "space-1", created.ID)] = value

	if status, _ = call(
		http.MethodPost,
		runPath,
		`{"occurrenceKey":"inactive","variables":{"subject":{"type":"string","literal":"x"}}}`,
	); status != http.StatusUnprocessableEntity {
		t.Fatalf("inactive run status=%d", status)
	}

	if status, _ = call(
		http.MethodPost,
		"/api/v1/workflows/"+created.ID+"/pause?workspaceId=space-1",
		`{"version":3}`,
	); status != http.StatusOK {
		t.Fatalf("pause status=%d", status)
	}

	if status, _ = call(
		http.MethodPost,
		"/api/v1/workflows/"+created.ID+"/archive?workspaceId=space-1",
		`{"version":4}`,
	); status != http.StatusOK {
		t.Fatalf("archive status=%d", status)
	}

	if status, raw = call(
		http.MethodGet,
		"/api/v1/workflows?workspaceId=space-1&archived=true",
		"",
	); status != http.StatusOK ||
		!strings.Contains(string(raw), created.ID) {
		t.Fatalf("archived list: %d %s", status, raw)
	}

	if status, _ = call(
		http.MethodPost,
		"/api/v1/workflows/"+created.ID+"/restore?workspaceId=space-1",
		`{"version":5}`,
	); status != http.StatusOK {
		t.Fatalf("restore status=%d", status)
	}

	if status, _ = call(
		http.MethodPost,
		"/api/v1/workflows/"+created.ID+"/pause?workspaceId=missing",
		`{"version":6}`,
	); status != http.StatusNotFound {
		t.Fatalf("cross-tenant missing resource status=%d", status)
	}
}
