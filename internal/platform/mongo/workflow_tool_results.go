package mongo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.girdra.dev/girdra/internal/workflowtools"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// WorkflowToolResultStore serializes each tool action with a durable Mongo claim.
// Expired claims become outcome_unknown; this store never automatically replays
// an operation whose business effect may already have happened.
type WorkflowToolResultStore struct {
	collection *mongo.Collection
	now        func() time.Time
}

func NewWorkflowToolResultStore(db *Database) *WorkflowToolResultStore {
	return &WorkflowToolResultStore{
		collection: db.DB.Collection("workflow_tool_results"),
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *WorkflowToolResultStore) Do(
	ctx context.Context,
	key workflowtools.Key,
	timeout time.Duration,
	now time.Time,
	operation func() (any, error),
) (any, error) {
	filter := bson.M{
		"owner_id": key.OwnerID, "workspace_id": key.WorkspaceID, "workflow_id": key.WorkflowID,
		"occurrence_key": key.OccurrenceKey, "action_index": key.ActionIndex,
	}
	claimToken := bson.NewObjectID()
	doc := bson.M{
		"owner_id":        key.OwnerID,
		"workspace_id":    key.WorkspaceID,
		"workflow_id":     key.WorkflowID,
		"occurrence_key":  key.OccurrenceKey,
		"action_index":    key.ActionIndex,
		"parameters_hash": key.ParametersHash,
		"state":           "running",
		"created_at":      now.UTC(),
		"claim_token":     claimToken,
	}

	_, err := s.collection.InsertOne(ctx, doc)
	if err == nil {
		return s.finish(ctx, filter, claimToken, operation)
	}

	if !mongo.IsDuplicateKeyError(err) {
		return nil, mapError(err)
	}

	return s.replayDuplicate(ctx, key, filter, timeout, now)
}

func (s *WorkflowToolResultStore) replayDuplicate(
	ctx context.Context,
	key workflowtools.Key,
	filter bson.M,
	timeout time.Duration,
	now time.Time,
) (any, error) {
	var existing struct {
		ParametersHash string `bson:"parameters_hash"`
	}
	if err := s.collection.FindOne(ctx, filter).Decode(&existing); err != nil {
		return nil, mapError(err)
	}

	if existing.ParametersHash != key.ParametersHash {
		return nil, errors.New("workflow tool idempotency key reused with different parameters")
	}

	if timeout > 0 {
		_, err := s.collection.UpdateOne(ctx, bson.M{
			"owner_id": key.OwnerID, "workspace_id": key.WorkspaceID, "workflow_id": key.WorkflowID,
			"occurrence_key": key.OccurrenceKey, "action_index": key.ActionIndex,
			"state": "running", "created_at": bson.M{"$lte": now.UTC().Add(-timeout)},
		}, bson.M{"$set": bson.M{"state": "outcome_unknown", "completed_at": now.UTC()}})
		if err != nil {
			return nil, mapError(err)
		}
	}

	return s.replay(ctx, filter)
}

func (s *WorkflowToolResultStore) finish(
	ctx context.Context,
	filter bson.M,
	token bson.ObjectID,
	operation func() (any, error),
) (any, error) {
	result, runErr := operation()

	update := bson.M{"state": "completed", "completed_at": s.now().UTC()}
	if runErr != nil {
		update["error"] = runErr.Error()
	} else if raw, marshalErr := bson.Marshal(bson.M{"value": result}); marshalErr != nil {
		runErr = fmt.Errorf("encode workflow tool result: %w", marshalErr)
		update["error"] = runErr.Error()
	} else {
		var envelope struct {
			Value bson.Raw `bson:"value"`
		}
		if decodeErr := bson.Unmarshal(raw, &envelope); decodeErr != nil {
			runErr = decodeErr
			update["error"] = decodeErr.Error()
		} else {
			update["result"] = envelope.Value
		}
	}

	ownedFilter := bson.M{}
	for key, value := range filter {
		ownedFilter[key] = value
	}

	ownedFilter["claim_token"] = token
	ownedFilter["state"] = "running"

	updated, err := s.collection.UpdateOne(ctx, ownedFilter, bson.M{"$set": update})
	if err != nil {
		return result, mapError(err)
	}

	if updated.MatchedCount == 0 {
		return result, errors.New("workflow tool claim expired while running; outcome requires manual reconciliation")
	}

	return result, runErr
}

func (s *WorkflowToolResultStore) replay(ctx context.Context, filter bson.M) (any, error) {
	var existing struct {
		State  string   `bson:"state"`
		Result bson.Raw `bson:"result"`
		Error  string   `bson:"error"`
	}
	if err := s.collection.FindOne(ctx, filter).Decode(&existing); err != nil {
		return nil, mapError(err)
	}

	if existing.State == "outcome_unknown" {
		return nil, errors.New(
			"workflow tool outcome is unknown after stale claim expiry; manual reconciliation required",
		)
	}

	if existing.State != "completed" {
		return nil, errors.New("workflow tool result is already claimed")
	}

	if existing.Error != "" {
		return nil, errors.New(existing.Error)
	}

	var result any
	if len(existing.Result) > 0 {
		if err := bson.Unmarshal(existing.Result, &result); err != nil {
			return nil, mapError(err)
		}
	}

	return result, nil
}

func workflowToolResultIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{{Keys: bson.D{
		{Key: "owner_id", Value: 1},
		{Key: "workspace_id", Value: 1},
		{Key: "workflow_id", Value: 1},
		{Key: "occurrence_key", Value: 1},
		{Key: "action_index", Value: 1},
	}, Options: options.Index().SetUnique(true)}}
}
