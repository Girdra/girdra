// Package workflow defines the persistence-independent workflow domain.
package workflow

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	MaxTriggers   = 16
	MaxVariables  = 64
	MaxActions    = 32
	MaxParameters = 32
	MaxRetries    = 5
	MaxKeyLength  = 200
)

type ValueType string

const (
	String  ValueType = "string"
	Number  ValueType = "number"
	Boolean ValueType = "boolean"
	Date    ValueType = "date"
)

type Variable struct {
	Name string    `json:"name"`
	Type ValueType `json:"type"`
}

type TriggerKind string

const (
	ItemEvent       TriggerKind = "item_event"
	Deadline        TriggerKind = "deadline"
	StatusAge       TriggerKind = "status_age"
	ExplicitCommand TriggerKind = "command"
	ProviderEvent   TriggerKind = "provider_event"
	Webhook         TriggerKind = "webhook"
)

// Trigger is declarative: Source and Event are identifiers interpreted by an adapter.
type Trigger struct {
	Kind       TriggerKind `json:"kind"`
	Source     string      `json:"source"`
	Event      string      `json:"event"`
	Status     string      `json:"status,omitempty"`
	Days       int         `json:"days,omitempty"`
	LocationID string      `json:"locationId,omitempty"`
	Conditions []Condition `json:"conditions,omitempty"`
}

// Condition is a deliberately small equality predicate over normalized item
// attributes. It does not evaluate expressions or access repositories.
type Condition struct {
	Field  string `json:"field"`
	Equals string `json:"equals"`
}

// Value is a literal or a bounded reference such as "$item.title".
type Value struct {
	Type      ValueType `json:"type"`
	Literal   any       `json:"literal,omitempty"`
	Reference string    `json:"reference,omitempty"`
}

type Action struct {
	Tool       string           `json:"tool"`
	Parameters map[string]Value `json:"parameters"`
}

type RetryPolicy struct {
	MaxAttempts  int           `json:"maxAttempts"`
	InitialDelay time.Duration `json:"initialDelay"`
	MaxDelay     time.Duration `json:"maxDelay"`
}

type Workflow struct {
	ID          string
	OwnerID     string
	WorkspaceID string
	Name        string
	Version     uint64
	Active      bool
	ArchivedAt  *time.Time
	Triggers    []Trigger
	Variables   []Variable
	Actions     []Action
	Retry       RetryPolicy
}

var (
	identifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,63}$`)
	reference  = regexp.MustCompile(`^\$([A-Za-z][A-Za-z0-9_.-]{0,63})$`)
)

// Validate keeps the workflow definition's closed-schema checks together.
//
//nolint:gocognit // Splitting these ordered cross-field invariants obscures validation.
func (w Workflow) Validate() error {
	if strings.TrimSpace(w.ID) == "" || strings.TrimSpace(w.OwnerID) == "" || strings.TrimSpace(w.WorkspaceID) == "" {
		return errors.New("workflow id, owner and workspace are required")
	}

	if strings.TrimSpace(w.Name) == "" || w.Version == 0 {
		return errors.New("workflow name and positive version are required")
	}

	if len(w.Triggers) == 0 || len(w.Triggers) > MaxTriggers || len(w.Variables) > MaxVariables ||
		len(w.Actions) == 0 ||
		len(w.Actions) > MaxActions {
		return errors.New("workflow complexity limit exceeded")
	}

	seenTriggers := map[string]bool{}

	for _, t := range w.Triggers {
		if !validTrigger(t) {
			return fmt.Errorf("invalid trigger %q", t.Kind)
		}

		if t.Kind == StatusAge {
			if t.Source != "productivity" || t.Event != "status_age" ||
				strings.TrimSpace(t.Status) == "" || len(t.Status) > 120 || t.Days < 1 || t.Days > 3650 ||
				!validKey(t.LocationID) || len(t.Conditions) > 16 {
				return errors.New("invalid status-age trigger")
			}

			for _, condition := range t.Conditions {
				if !identifier.MatchString(condition.Field) || len(condition.Equals) > 200 {
					return errors.New("invalid status-age condition")
				}
			}
		}

		key := string(t.Kind) + ":" + t.Source + ":" + t.Event
		if seenTriggers[key] {
			return fmt.Errorf("duplicate trigger %q", key)
		}

		seenTriggers[key] = true
	}

	vars := make(map[string]ValueType, len(w.Variables))

	hasStatusAge := false
	for _, trigger := range w.Triggers {
		hasStatusAge = hasStatusAge || trigger.Kind == StatusAge
	}

	for _, v := range w.Variables {
		if !identifier.MatchString(v.Name) || !validType(v.Type) || vars[v.Name] != "" {
			return fmt.Errorf("invalid or duplicate variable %q", v.Name)
		}

		if hasStatusAge && !validStatusAgeVariable(v) {
			return fmt.Errorf("status-age workflows cannot declare variable %q", v.Name)
		}

		vars[v.Name] = v.Type
	}

	for _, a := range w.Actions {
		if !identifier.MatchString(a.Tool) || len(a.Parameters) > MaxParameters {
			return fmt.Errorf("invalid tool or too many parameters")
		}

		for key, val := range a.Parameters {
			if !identifier.MatchString(key) || !validType(val.Type) {
				return fmt.Errorf("invalid parameter %q", key)
			}

			if val.Reference != "" {
				match := reference.FindStringSubmatch(val.Reference)
				if match == nil {
					return fmt.Errorf("unbounded or invalid reference %q", val.Reference)
				}

				if vars[match[1]] != val.Type {
					return fmt.Errorf("unknown or mismatched variable reference %q", val.Reference)
				}
			} else if !literalMatches(val.Type, val.Literal) {
				return fmt.Errorf("literal type mismatch for %q", key)
			}
		}
	}

	if w.Retry.MaxAttempts < 1 || w.Retry.MaxAttempts > MaxRetries || w.Retry.InitialDelay < 0 ||
		w.Retry.MaxDelay < w.Retry.InitialDelay {
		return errors.New("invalid bounded retry policy")
	}

	return nil
}

func validStatusAgeVariable(variable Variable) bool {
	switch variable.Name {
	case "itemId", "title", "listId", "status", "type", "owner":
		return variable.Type == String
	case "itemVersion":
		return variable.Type == Number
	case "statusChangedAt":
		return variable.Type == Date
	default:
		return false
	}
}

func validTrigger(t Trigger) bool {
	if !identifier.MatchString(t.Source) || !identifier.MatchString(t.Event) {
		return false
	}

	switch t.Kind {
	case ItemEvent, Deadline, StatusAge, ExplicitCommand, ProviderEvent, Webhook:
		return true
	}

	return false
}
func validType(t ValueType) bool { return t == String || t == Number || t == Boolean || t == Date }
func literalMatches(t ValueType, v any) bool {
	switch t {
	case String:
		_, ok := v.(string)

		return ok
	case Number:
		switch v.(type) {
		case int, int32, int64, float64:
			return true
		}
	case Boolean:
		_, ok := v.(bool)

		return ok
	case Date:
		_, ok := v.(time.Time)

		return ok
	}

	return false
}

type Tool interface {
	Execute(context.Context, ToolRequest) (any, error)
}
type ToolRequest struct {
	// OwnerID and WorkspaceID are authoritative execution scope. Tools must not
	// accept scope from action parameters.
	OwnerID        string
	WorkspaceID    string
	WorkflowID     string
	OccurrenceKey  string
	IdempotencyKey string
	ActionIndex    int
	Parameters     map[string]any
}
type ToolRegistry interface {
	Resolve(name string) (Tool, bool)
}
type ToolRegistryMap map[string]Tool

func (r ToolRegistryMap) Resolve(name string) (Tool, bool) {
	t, ok := r[name]

	return t, ok
}

type Repository interface {
	Get(context.Context, string, string, string) (Workflow, error)
	List(context.Context, string, string, bool) ([]Workflow, error)
	Create(context.Context, Workflow) error
	Save(context.Context, Workflow, uint64) error
	FindExecution(context.Context, string, string, string, string) (Execution, bool, error)
	// SaveExecutionIfAbsent must atomically enforce uniqueness on workflow and occurrence.
	SaveExecutionIfAbsent(context.Context, Execution) (Execution, bool, error)
}

type ActionResult struct {
	Index  int    `json:"index"`
	Tool   string `json:"tool"`
	Status string `json:"status"`
	Output any    `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}
type Execution struct {
	OwnerID        string         `json:"ownerId"`
	WorkspaceID    string         `json:"workspaceId"`
	WorkflowID     string         `json:"workflowId"`
	OccurrenceKey  string         `json:"occurrenceKey"`
	IdempotencyKey string         `json:"idempotencyKey"`
	StartedAt      time.Time      `json:"startedAt"`
	FinishedAt     time.Time      `json:"finishedAt"`
	Actions        []ActionResult `json:"actions"`
	Success        bool           `json:"success"`
}

type Executor struct {
	Repository Repository
	Tools      ToolRegistry
	Clock      func() time.Time
}

// Run executes only registered tools. The occurrence key is supplied by the trigger adapter,
// keeping event identity outside the domain while ensuring re-delivery is safe.
//
//nolint:gocognit // The sequence makes validation, execution and durable replay ordering explicit.
func (e Executor) Run(
	ctx context.Context,
	ownerID, workspaceID, workflowID, occurrenceKey string,
	inputs map[string]Value,
) (Execution, error) {
	if e.Repository == nil || e.Tools == nil {
		return Execution{}, errors.New("workflow executor is not configured")
	}

	if !validKey(ownerID) || !validKey(workspaceID) || !validKey(workflowID) || !validKey(occurrenceKey) {
		return Execution{}, errors.New("owner, workspace and occurrence keys are required and bounded")
	}

	w, err := e.Repository.Get(ctx, ownerID, workspaceID, workflowID)
	if err != nil {
		return Execution{}, err
	}

	if err = w.Validate(); err != nil {
		return Execution{}, err
	}

	if !w.Active || w.ArchivedAt != nil {
		return Execution{}, errors.New("workflow is inactive or archived")
	}

	if prior, ok, err := e.Repository.FindExecution(ctx, ownerID, workspaceID, workflowID, occurrenceKey); err != nil {
		return Execution{}, err
	} else if ok {
		if !prior.Success {
			return prior, executionFailureError(prior)
		}

		return prior, nil
	}

	exec := Execution{
		OwnerID:        ownerID,
		WorkspaceID:    workspaceID,
		WorkflowID:     workflowID,
		OccurrenceKey:  occurrenceKey,
		IdempotencyKey: workflowID + ":" + occurrenceKey,
		StartedAt:      e.now(),
	}
	variables := map[string]any{}

	for _, v := range w.Variables {
		value, ok := inputs[v.Name]
		if !ok || value.Type != v.Type || value.Reference != "" || !literalMatches(v.Type, value.Literal) {
			return Execution{}, fmt.Errorf("missing or invalid input variable %q", v.Name)
		}

		variables[v.Name] = value.Literal
	}

	for _, action := range w.Actions {
		if _, ok := e.Tools.Resolve(action.Tool); !ok {
			return Execution{}, fmt.Errorf("tool %q is not registered", action.Tool)
		}
	}

	for i, action := range w.Actions {
		tool, ok := e.Tools.Resolve(action.Tool)
		if !ok { // Registry implementations must remain stable during one run.
			return Execution{}, fmt.Errorf("tool %q is not registered", action.Tool)
		}

		params := make(map[string]any, len(action.Parameters))
		for name, value := range action.Parameters {
			if value.Reference != "" {
				params[name] = variables[strings.TrimPrefix(value.Reference, "$")]
			} else {
				params[name] = value.Literal
			}
		}

		var (
			output any
			runErr error
		)
		for attempt := 1; attempt <= w.Retry.MaxAttempts; attempt++ {
			output, runErr = tool.Execute(ctx, ToolRequest{
				OwnerID: ownerID, WorkspaceID: workspaceID,
				WorkflowID: workflowID, OccurrenceKey: occurrenceKey,
				IdempotencyKey: fmt.Sprintf("%s:%s:%d", workflowID, occurrenceKey, i),
				ActionIndex:    i, Parameters: params,
			})
			if runErr == nil || attempt == w.Retry.MaxAttempts {
				break
			}

			delay := w.Retry.InitialDelay
			for n := 1; n < attempt && delay < w.Retry.MaxDelay; n++ {
				if delay > w.Retry.MaxDelay/2 {
					delay = w.Retry.MaxDelay

					break
				}

				delay *= 2
			}

			if delay > w.Retry.MaxDelay {
				delay = w.Retry.MaxDelay
			}

			if delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()

					runErr = ctx.Err()
					attempt = w.Retry.MaxAttempts
				case <-timer.C:
				}
			}
		}

		result := ActionResult{Index: i, Tool: action.Tool, Status: "succeeded", Output: output}
		if runErr != nil {
			result.Status = "failed"
			result.Error = runErr.Error()
			exec.Actions = append(exec.Actions, result)
			exec.FinishedAt = e.now()
			exec.Success = false

			persisted, _, saveErr := e.Repository.SaveExecutionIfAbsent(ctx, exec)
			if saveErr != nil {
				return exec, saveErr
			}

			return persisted, runErr
		}

		exec.Actions = append(exec.Actions, result)
	}

	exec.FinishedAt = e.now()
	exec.Success = true

	persisted, _, err := e.Repository.SaveExecutionIfAbsent(ctx, exec)
	if err != nil {
		return persisted, err
	}

	if !persisted.Success {
		return persisted, executionFailureError(persisted)
	}

	return persisted, nil
}

func (e Executor) now() time.Time {
	if e.Clock != nil {
		return e.Clock().UTC()
	}

	return time.Now().UTC()
}

func executionFailureError(execution Execution) error {
	message := "workflow execution previously failed"

	for i := len(execution.Actions) - 1; i >= 0; i-- {
		if execution.Actions[i].Error != "" {
			message += ": " + execution.Actions[i].Error

			break
		}
	}

	return errors.New(message)
}

func validKey(s string) bool { return strings.TrimSpace(s) != "" && len(s) <= MaxKeyLength }
