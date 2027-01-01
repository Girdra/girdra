package mongo

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/workflow"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// WorkflowRepository is the MongoDB adapter for the generic workflow engine.
// All lookups and writes include owner/workspace to prevent cross-tenant access.
type WorkflowRepository struct {
	workflows  *mongo.Collection
	executions *mongo.Collection
}

func NewWorkflowRepository(db *Database) *WorkflowRepository {
	return &WorkflowRepository{
		workflows:  db.DB.Collection("workflows"),
		executions: db.DB.Collection("workflow_executions"),
	}
}

type workflowDocument struct {
	ID          string                `bson:"id"`
	OwnerID     string                `bson:"owner_id"`
	WorkspaceID string                `bson:"workspace_id"`
	Name        string                `bson:"name"`
	Version     uint64                `bson:"version"`
	Active      bool                  `bson:"active"`
	ArchivedAt  *time.Time            `bson:"archived_at"`
	Triggers    []workflowTriggerDTO  `bson:"triggers"`
	Variables   []workflowVariableDTO `bson:"variables"`
	Actions     []workflowActionDTO   `bson:"actions"`
	Retry       workflowRetryDTO      `bson:"retry"`
	UpdatedAt   time.Time             `bson:"updated_at"`
}

type workflowTriggerDTO struct {
	Kind       workflow.TriggerKind   `bson:"kind"`
	Source     string                 `bson:"source"`
	Event      string                 `bson:"event"`
	Status     string                 `bson:"status,omitempty"`
	Days       int                    `bson:"days,omitempty"`
	LocationID string                 `bson:"location_id,omitempty"`
	Conditions []workflowConditionDTO `bson:"conditions,omitempty"`
}

type workflowConditionDTO struct {
	Field  string `bson:"field"`
	Equals string `bson:"equals"`
}

type workflowVariableDTO struct {
	Name string             `bson:"name"`
	Type workflow.ValueType `bson:"type"`
}

type workflowValueDTO struct {
	Type      workflow.ValueType `bson:"type"`
	Literal   any                `bson:"literal,omitempty"`
	Reference string             `bson:"reference,omitempty"`
}

type workflowActionDTO struct {
	Tool       string                      `bson:"tool"`
	Parameters map[string]workflowValueDTO `bson:"parameters"`
}

type workflowRetryDTO struct {
	MaxAttempts  int           `bson:"max_attempts"`
	InitialDelay time.Duration `bson:"initial_delay"`
	MaxDelay     time.Duration `bson:"max_delay"`
}

type workflowExecutionDTO struct {
	OwnerID        string                    `bson:"owner_id"`
	WorkspaceID    string                    `bson:"workspace_id"`
	WorkflowID     string                    `bson:"workflow_id"`
	OccurrenceKey  string                    `bson:"occurrence_key"`
	IdempotencyKey string                    `bson:"idempotency_key"`
	StartedAt      time.Time                 `bson:"started_at"`
	FinishedAt     time.Time                 `bson:"finished_at"`
	Actions        []workflowActionResultDTO `bson:"actions"`
	Success        bool                      `bson:"success"`
}

type workflowActionResultDTO struct {
	Index  int    `bson:"index"`
	Tool   string `bson:"tool"`
	Status string `bson:"status"`
	Output any    `bson:"output,omitempty"`
	Error  string `bson:"error,omitempty"`
}

func workflowExecutionDocument(value workflow.Execution) workflowExecutionDTO {
	actions := make([]workflowActionResultDTO, len(value.Actions))
	for i, action := range value.Actions {
		actions[i] = workflowActionResultDTO{
			Index: action.Index, Tool: action.Tool, Status: action.Status,
			Output: action.Output, Error: action.Error,
		}
	}

	return workflowExecutionDTO{
		OwnerID: value.OwnerID, WorkspaceID: value.WorkspaceID, WorkflowID: value.WorkflowID,
		OccurrenceKey: value.OccurrenceKey, IdempotencyKey: value.IdempotencyKey,
		StartedAt: value.StartedAt.UTC(), FinishedAt: value.FinishedAt.UTC(),
		Actions: actions, Success: value.Success,
	}
}

func (d workflowExecutionDTO) domain() workflow.Execution {
	actions := make([]workflow.ActionResult, len(d.Actions))
	for i, action := range d.Actions {
		actions[i] = workflow.ActionResult{
			Index: action.Index, Tool: action.Tool, Status: action.Status,
			Output: action.Output, Error: action.Error,
		}
	}

	return workflow.Execution{
		OwnerID: d.OwnerID, WorkspaceID: d.WorkspaceID, WorkflowID: d.WorkflowID,
		OccurrenceKey: d.OccurrenceKey, IdempotencyKey: d.IdempotencyKey,
		StartedAt: d.StartedAt.UTC(), FinishedAt: d.FinishedAt.UTC(),
		Actions: actions, Success: d.Success,
	}
}

func workflowToDocument(value workflow.Workflow) workflowDocument {
	triggers := make([]workflowTriggerDTO, len(value.Triggers))
	for i, trigger := range value.Triggers {
		conditions := make([]workflowConditionDTO, len(trigger.Conditions))
		for j, condition := range trigger.Conditions {
			conditions[j] = workflowConditionDTO{Field: condition.Field, Equals: condition.Equals}
		}

		triggers[i] = workflowTriggerDTO{
			Kind: trigger.Kind, Source: trigger.Source, Event: trigger.Event, Status: trigger.Status,
			Days: trigger.Days, LocationID: trigger.LocationID, Conditions: conditions,
		}
	}

	actions := make([]workflowActionDTO, len(value.Actions))
	for i, action := range value.Actions {
		parameters := make(map[string]workflowValueDTO, len(action.Parameters))
		for key, parameter := range action.Parameters {
			parameters[key] = workflowValueDTO{
				Type: parameter.Type, Literal: parameter.Literal, Reference: parameter.Reference,
			}
		}

		actions[i] = workflowActionDTO{Tool: action.Tool, Parameters: parameters}
	}

	variables := make([]workflowVariableDTO, len(value.Variables))
	for i, variable := range value.Variables {
		variables[i] = workflowVariableDTO{Name: variable.Name, Type: variable.Type}
	}

	return workflowDocument{
		ID: value.ID, OwnerID: value.OwnerID, WorkspaceID: value.WorkspaceID, Name: value.Name,
		Version: value.Version, Active: value.Active, ArchivedAt: value.ArchivedAt,
		Triggers: triggers, Variables: variables, Actions: actions,
		Retry: workflowRetryDTO{
			MaxAttempts: value.Retry.MaxAttempts, InitialDelay: value.Retry.InitialDelay,
			MaxDelay: value.Retry.MaxDelay,
		},
		UpdatedAt: time.Now().UTC(),
	}
}

func (d workflowDocument) domain() workflow.Workflow {
	triggers := make([]workflow.Trigger, len(d.Triggers))
	for i, trigger := range d.Triggers {
		conditions := make([]workflow.Condition, len(trigger.Conditions))
		for j, condition := range trigger.Conditions {
			conditions[j] = workflow.Condition{Field: condition.Field, Equals: condition.Equals}
		}

		triggers[i] = workflow.Trigger{
			Kind: trigger.Kind, Source: trigger.Source, Event: trigger.Event, Status: trigger.Status,
			Days: trigger.Days, LocationID: trigger.LocationID, Conditions: conditions,
		}
	}

	actions := make([]workflow.Action, len(d.Actions))
	for i, action := range d.Actions {
		parameters := make(map[string]workflow.Value, len(action.Parameters))
		for key, parameter := range action.Parameters {
			parameters[key] = workflow.Value{
				Type: parameter.Type, Literal: parameter.Literal, Reference: parameter.Reference,
			}
		}

		actions[i] = workflow.Action{Tool: action.Tool, Parameters: parameters}
	}

	variables := make([]workflow.Variable, len(d.Variables))
	for i, variable := range d.Variables {
		variables[i] = workflow.Variable{Name: variable.Name, Type: variable.Type}
	}

	return workflow.Workflow{
		ID: d.ID, OwnerID: d.OwnerID, WorkspaceID: d.WorkspaceID, Name: d.Name,
		Version: d.Version, Active: d.Active, ArchivedAt: d.ArchivedAt,
		Triggers: triggers, Variables: variables, Actions: actions,
		Retry: workflow.RetryPolicy{
			MaxAttempts: d.Retry.MaxAttempts, InitialDelay: d.Retry.InitialDelay,
			MaxDelay: d.Retry.MaxDelay,
		},
	}
}

func (r *WorkflowRepository) Get(ctx context.Context, owner, workspace, id string) (workflow.Workflow, error) {
	var doc workflowDocument

	err := r.workflows.FindOne(ctx, bson.M{"id": id, "owner_id": owner, "workspace_id": workspace}).
		Decode(&doc)
	if err != nil {
		return workflow.Workflow{}, mapError(err)
	}

	return doc.domain(), nil
}

func (r *WorkflowRepository) FindExecution(
	ctx context.Context,
	owner, workspace, id, key string,
) (workflow.Execution, bool, error) {
	var value workflowExecutionDTO

	err := r.executions.FindOne(ctx, bson.M{"owner_id": owner, "workspace_id": workspace, "workflow_id": id, "occurrence_key": key}).
		Decode(&value)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return workflow.Execution{}, false, nil
	}

	if err != nil {
		return workflow.Execution{}, false, mapError(err)
	}

	return value.domain(), true, nil
}

func (r *WorkflowRepository) SaveExecutionIfAbsent(
	ctx context.Context,
	value workflow.Execution,
) (workflow.Execution, bool, error) {
	_, err := r.executions.InsertOne(ctx, workflowExecutionDocument(value))
	if mongo.IsDuplicateKeyError(err) {
		existing, _, readErr := r.FindExecution(
			ctx,
			value.OwnerID,
			value.WorkspaceID,
			value.WorkflowID,
			value.OccurrenceKey,
		)

		return existing, false, readErr
	}

	return value, err == nil, mapError(err)
}

// Create inserts a workflow at version 1. Owner and workspace are part of its identity.
func (r *WorkflowRepository) Create(ctx context.Context, value workflow.Workflow) error {
	if err := value.Validate(); err != nil {
		return err
	}

	_, err := r.workflows.InsertOne(ctx, workflowToDocument(value))

	return mapError(err)
}

func (r *WorkflowRepository) List(
	ctx context.Context,
	owner, workspace string,
	archived bool,
) ([]workflow.Workflow, error) {
	filter := bson.M{"owner_id": owner, "workspace_id": workspace}
	if archived {
		filter["archived_at"] = bson.M{"$ne": nil}
	} else {
		filter["archived_at"] = nil
	}

	cursor, err := r.workflows.Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "updated_at", Value: -1}, {Key: "id", Value: 1}}),
	)
	if err != nil {
		return nil, mapError(err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	var docs []workflowDocument
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, mapError(err)
	}

	values := make([]workflow.Workflow, 0, len(docs))
	for _, doc := range docs {
		values = append(values, doc.domain())
	}

	return values, nil
}

// Save replaces a workflow only when its tenant and expected version match.
func (r *WorkflowRepository) Save(ctx context.Context, value workflow.Workflow, expectedVersion uint64) error {
	if err := value.Validate(); err != nil {
		return err
	}

	doc := workflowToDocument(value)
	doc.Version = expectedVersion + 1

	result, err := r.workflows.ReplaceOne(ctx, bson.M{
		"id": value.ID, "owner_id": value.OwnerID,
		"workspace_id": value.WorkspaceID, "version": expectedVersion, "archived_at": nil,
	}, doc, options.Replace())
	if err != nil {
		return mapError(err)
	}

	if result.MatchedCount == 0 {
		return errors.New("workflow not found, archived, or version conflict")
	}

	return nil
}

var _ workflow.Repository = (*WorkflowRepository)(nil)
