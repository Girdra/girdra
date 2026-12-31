package workflow

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memoryRepository struct {
	workflow   Workflow
	executions map[string]Execution
}

type concurrentFailureRepository struct {
	*memoryRepository
	prior Execution
}

func (r *memoryRepository) Get(_ context.Context, owner, workspace, id string) (Workflow, error) {
	if owner != r.workflow.OwnerID || workspace != r.workflow.WorkspaceID || id != r.workflow.ID {
		return Workflow{}, errors.New("not found")
	}

	return r.workflow, nil
}

func (r *memoryRepository) List(context.Context, string, string, bool) ([]Workflow, error) {
	return []Workflow{r.workflow}, nil
}
func (r *memoryRepository) Create(context.Context, Workflow) error       { return nil }
func (r *memoryRepository) Save(context.Context, Workflow, uint64) error { return nil }
func (r *memoryRepository) FindExecution(_ context.Context, owner, workspace, id, key string) (Execution, bool, error) {
	x, ok := r.executions[id+":"+key]
	if ok && (x.OwnerID != owner || x.WorkspaceID != workspace) {
		return Execution{}, false, nil
	}

	return x, ok, nil
}

func (r *memoryRepository) SaveExecutionIfAbsent(_ context.Context, x Execution) (Execution, bool, error) {
	key := x.WorkflowID + ":" + x.OccurrenceKey
	if old, ok := r.executions[key]; ok {
		return old, false, nil
	}

	r.executions[key] = x

	return x, true, nil
}

func (r *concurrentFailureRepository) SaveExecutionIfAbsent(
	context.Context,
	Execution,
) (Execution, bool, error) {
	return r.prior, false, nil
}

type toolFunc func(context.Context, ToolRequest) (any, error)

func (f toolFunc) Execute(c context.Context, p ToolRequest) (any, error) { return f(c, p) }
func validWorkflow() Workflow {
	return Workflow{
		ID:          "wf",
		OwnerID:     "owner",
		WorkspaceID: "space",
		Name:        "Reminder",
		Version:     1,
		Active:      true,
		Triggers:    []Trigger{{Kind: ExplicitCommand, Source: "api", Event: "run"}},
		Variables:   []Variable{{Name: "subject", Type: String}},
		Actions: []Action{
			{Tool: "notify", Parameters: map[string]Value{"text": {Type: String, Reference: "$subject"}}},
		},
		Retry: RetryPolicy{MaxAttempts: 1},
	}
}

func TestValidateWorkflow(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Workflow)
	}{
		{"missing ownership", func(w *Workflow) { w.OwnerID = "" }},
		{"missing trigger", func(w *Workflow) { w.Triggers = nil }},
		{"too many actions", func(w *Workflow) { w.Actions = make([]Action, MaxActions+1) }},
		{"unknown trigger", func(w *Workflow) { w.Triggers[0].Kind = "script" }},
		{
			"unbounded reference",
			func(w *Workflow) { w.Actions[0].Parameters["text"] = Value{Type: String, Reference: "$subject + 1"} },
		},
		{
			"unknown reference",
			func(w *Workflow) { w.Actions[0].Parameters["text"] = Value{Type: String, Reference: "$absent"} },
		},
		{
			"type mismatch",
			func(w *Workflow) { w.Actions[0].Parameters["text"] = Value{Type: Number, Reference: "$subject"} },
		},
		{"invalid retry", func(w *Workflow) { w.Retry.MaxAttempts = MaxRetries + 1 }},
		{"wrong literal", func(w *Workflow) { w.Actions[0].Parameters["text"] = Value{Type: Boolean, Literal: "no"} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := validWorkflow()
			tt.mutate(&w)

			if w.Validate() == nil {
				t.Fatal("expected validation error")
			}
		})
	}

	if err := validWorkflow().Validate(); err != nil {
		t.Fatalf("valid workflow rejected: %v", err)
	}

	statusAge := validWorkflow()

	statusAge.Triggers = []Trigger{{
		Kind: StatusAge, Source: "productivity", Event: "status_age",
		Status: "En cours", Days: 7, LocationID: "list-1",
		Conditions: []Condition{{Field: "type", Equals: "task"}},
	}}
	statusAge.Variables = []Variable{{Name: "itemId", Type: String}}

	statusAge.Actions[0].Parameters = map[string]Value{
		"text": {Type: String, Reference: "$itemId"},
	}
	if err := statusAge.Validate(); err != nil {
		t.Fatalf("valid status-age workflow rejected: %v", err)
	}

	statusAge.Triggers[0].Event = "unknown"
	if err := statusAge.Validate(); err == nil {
		t.Fatal("status-age workflow with an unknown event was accepted")
	}

	statusAge.Triggers[0].Event = "status_age"

	statusAge.Variables[0].Name = "custom"
	if err := statusAge.Validate(); err == nil {
		t.Fatal("status-age workflow with an unbounded variable was accepted")
	}

	statusAge.Variables[0].Name = "itemId"

	statusAge.Variables[0].Type = Number
	if err := statusAge.Validate(); err == nil {
		t.Fatal("status-age workflow with an invalid built-in variable type was accepted")
	}

	statusAge.Variables[0].Type = String

	statusAge.Triggers[0].Days = 0
	if err := statusAge.Validate(); err == nil {
		t.Fatal("status-age workflow without a duration was accepted")
	}
}

func TestRunExecutesRegisteredToolAndIsIdempotent(t *testing.T) {
	r := &memoryRepository{workflow: validWorkflow(), executions: map[string]Execution{}}
	calls := 0
	e := Executor{
		Repository: r,
		Tools: ToolRegistryMap{"notify": toolFunc(func(_ context.Context, p ToolRequest) (any, error) {
			calls++

			return p.Parameters["text"], nil
		})},
		Clock: func() time.Time { return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) },
	}
	input := map[string]Value{"subject": {Type: String, Literal: "Due date"}}

	first, err := e.Run(context.Background(), "owner", "space", "wf", "item:123", input)
	if err != nil {
		t.Fatal(err)
	}

	second, err := e.Run(context.Background(), "owner", "space", "wf", "item:123", input)
	if err != nil {
		t.Fatal(err)
	}

	if calls != 1 || !first.Success || second.IdempotencyKey != "wf:item:123" ||
		second.Actions[0].Output != "Due date" {
		t.Fatalf("unexpected result: %#v calls=%d", second, calls)
	}
}

func TestRunReturnsPreviouslyFailedExecutionAsFailure(t *testing.T) {
	r := &memoryRepository{
		workflow: validWorkflow(),
		executions: map[string]Execution{
			"wf:occ": {
				OwnerID:        "owner",
				WorkspaceID:    "space",
				WorkflowID:     "wf",
				OccurrenceKey:  "occ",
				IdempotencyKey: "wf:occ",
				Actions: []ActionResult{{
					Index:  0,
					Tool:   "notify",
					Status: "failed",
					Error:  "outcome unknown",
				}},
				Success: false,
			},
		},
	}
	calls := 0
	e := Executor{
		Repository: r,
		Tools: ToolRegistryMap{"notify": toolFunc(func(context.Context, ToolRequest) (any, error) {
			calls++

			return nil, nil
		})},
	}

	prior, err := e.Run(
		context.Background(),
		"owner",
		"space",
		"wf",
		"occ",
		map[string]Value{"subject": {Type: String, Literal: "x"}},
	)
	if err == nil || prior.Success || calls != 0 {
		t.Fatalf("failed execution was replayed as success: prior=%+v err=%v calls=%d", prior, err, calls)
	}
}

func TestRunReturnsConcurrentFailedExecutionAsFailure(t *testing.T) {
	prior := Execution{
		OwnerID:        "owner",
		WorkspaceID:    "space",
		WorkflowID:     "wf",
		OccurrenceKey:  "occ",
		IdempotencyKey: "wf:occ",
		Actions: []ActionResult{{
			Index:  0,
			Tool:   "notify",
			Status: "failed",
			Error:  "outcome unknown",
		}},
		Success: false,
	}
	r := &concurrentFailureRepository{
		memoryRepository: &memoryRepository{workflow: validWorkflow(), executions: map[string]Execution{}},
		prior:            prior,
	}
	e := Executor{
		Repository: r,
		Tools: ToolRegistryMap{"notify": toolFunc(func(context.Context, ToolRequest) (any, error) {
			return "ok", nil
		})},
	}

	result, err := e.Run(
		context.Background(),
		"owner",
		"space",
		"wf",
		"occ",
		map[string]Value{"subject": {Type: String, Literal: "x"}},
	)
	if err == nil || result.Success {
		t.Fatalf("concurrent failed execution was returned as success: result=%+v err=%v", result, err)
	}
}

func TestRunRequiresMatchingOwnerAndWorkspace(t *testing.T) {
	r := &memoryRepository{workflow: validWorkflow(), executions: map[string]Execution{}}
	calls := 0
	e := Executor{
		Repository: r,
		Tools: ToolRegistryMap{"notify": toolFunc(func(context.Context, ToolRequest) (any, error) {
			calls++

			return nil, nil
		})},
	}

	input := map[string]Value{"subject": {Type: String, Literal: "x"}}
	for _, scope := range [][2]string{{"other-owner", "space"}, {"owner", "other-space"}} {
		if _, err := e.Run(context.Background(), scope[0], scope[1], "wf", "occ", input); err == nil {
			t.Fatalf("cross-tenant run unexpectedly succeeded for %v", scope)
		}
	}

	if calls != 0 {
		t.Fatalf("cross-tenant tool invocation count = %d, want 0", calls)
	}
}

func TestRunRejectsInactiveMissingInputsAndUnregisteredTools(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*memoryRepository, *ToolRegistryMap)
		input map[string]Value
	}{
		{
			"inactive",
			func(r *memoryRepository, _ *ToolRegistryMap) { r.workflow.Active = false },
			map[string]Value{"subject": {Type: String, Literal: "x"}},
		},
		{"missing input", func(*memoryRepository, *ToolRegistryMap) {}, nil},
		{
			"unregistered tool",
			func(r *memoryRepository, tools *ToolRegistryMap) { *tools = ToolRegistryMap{} },
			map[string]Value{"subject": {Type: String, Literal: "x"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &memoryRepository{workflow: validWorkflow(), executions: map[string]Execution{}}
			tools := ToolRegistryMap{
				"notify": toolFunc(func(context.Context, ToolRequest) (any, error) { return nil, nil }),
			}
			tc.setup(r, &tools)

			e := Executor{Repository: r, Tools: tools}
			if _, err := e.Run(context.Background(), "owner", "space", "wf", "occ", tc.input); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestRunPassesAuthoritativeScopeAndStableActionKey(t *testing.T) {
	r := &memoryRepository{workflow: validWorkflow(), executions: map[string]Execution{}}
	e := Executor{
		Repository: r,
		Tools: ToolRegistryMap{"notify": toolFunc(func(_ context.Context, req ToolRequest) (any, error) {
			if req.OwnerID != "owner" || req.WorkspaceID != "space" {
				t.Fatalf("tool received wrong scope: owner=%q workspace=%q", req.OwnerID, req.WorkspaceID)
			}

			if req.IdempotencyKey != "wf:item:123:0" {
				t.Fatalf("unstable action key: %q", req.IdempotencyKey)
			}

			return nil, nil
		})},
	}

	_, err := e.Run(context.Background(), "owner", "space", "wf", "item:123",
		map[string]Value{"subject": {Type: String, Literal: "x"}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRunUsesBoundedRetriesAndExplainsFailure(t *testing.T) {
	w := validWorkflow()
	w.Retry = RetryPolicy{MaxAttempts: 3}
	r := &memoryRepository{workflow: w, executions: map[string]Execution{}}
	calls := 0
	e := Executor{
		Repository: r,
		Tools: ToolRegistryMap{"notify": toolFunc(func(_ context.Context, req ToolRequest) (any, error) {
			calls++

			if req.IdempotencyKey != "wf:occ:0" {
				t.Fatalf("unexpected action key: %s", req.IdempotencyKey)
			}

			return nil, errors.New("provider unavailable")
		})},
	}

	result, err := e.Run(
		context.Background(),
		"owner",
		"space",
		"wf",
		"occ",
		map[string]Value{"subject": {Type: String, Literal: "x"}},
	)
	if err == nil || calls != 3 || result.Success || len(result.Actions) != 1 || result.Actions[0].Status != "failed" ||
		result.Actions[0].Error != "provider unavailable" {
		t.Fatalf("result=%#v calls=%d err=%v", result, calls, err)
	}
}
