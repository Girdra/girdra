package mongo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.girdra.dev/girdra/internal/live"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Invalidation is a compact notice that a client should reload a scoped view.
// Empty identifiers mean that the corresponding scope must be refreshed broadly.
type Invalidation = live.Event

// InvalidationHandler receives projected change-stream events. Each process
// consumes the shared MongoDB stream and delivers events to its local clients.
type InvalidationHandler func(context.Context, live.Event)

type liveChangeEvent struct {
	OperationType string `bson:"operationType"`
	Namespace     struct {
		Collection string `bson:"coll"`
	} `bson:"ns"`
	DocumentKey struct {
		ID bson.RawValue `bson:"_id"`
	} `bson:"documentKey"`
	FullDocument bson.M `bson:"fullDocument"`
	Before       bson.M `bson:"fullDocumentBeforeChange"`
}

// documentKeyString renders any _id type: Mongo generates ObjectID values for documents
// without an explicit _id, which the v2 driver refuses to decode into a plain string.
func documentKeyString(id bson.RawValue) string {
	switch id.Type {
	case bson.TypeString:
		return id.StringValue()
	case bson.TypeObjectID:
		return id.ObjectID().Hex()
	case 0:
		return ""
	default:
		return id.String()
	}
}

// ProjectInvalidation maps supported persisted DTO shapes to a scoped notice.
// It accepts BSON maps so no persistence representation leaks outside mongo.
func ProjectInvalidation(collection string, event liveChangeEvent) (live.Event, bool) {
	doc := event.FullDocument
	if doc == nil {
		doc = event.Before
	}

	switch collection {
	case "notifications",
		"inbox_preferences",
		"organization_items",
		"organization_lists",
		"organization_spaces",
		"organization_folders",
		"organization_field_definitions",
		"organization_options",
		"organization_task_types",
		"organization_item_templates",
		"productivity_dashboards",
		"saved_views",
		"recurrence_rules",
		"recurrence_occurrences",
		"github_pull_requests",
		githubActionRunsCollection,
		githubActionJobsCollection,
		githubActionWorkflowsCollection,
		githubCheckRunsCollection:
	default:
		return live.Event{}, false
	}

	owner := firstString(doc, "owner_id", "ownerid")
	if owner == "" {
		owner = firstString(doc, "user_id", "userid")
	}

	if owner == "" {
		return live.Event{}, false
	}

	inv := live.Event{
		OwnerID:  owner,
		Scope:    live.ScopeOwner,
		Resource: collection,
		Version:  versionField(doc, "version"),
	}
	switch collection {
	case "notifications", "inbox_preferences":
		inv.Resource = "inbox"
		inv.WorkspaceID = stringField(doc, "workspace_id")
	case "organization_options":
		inv.Resource = "option"
	case "github_pull_requests", githubActionRunsCollection, githubActionJobsCollection,
		githubActionWorkflowsCollection, githubCheckRunsCollection:
		// GitHub read models change often (one delivery per job and check):
		// a dedicated resource lets only the GitHub views reload.
		inv.Resource = "github"
		inv.ListID, inv.WorkspaceID = "", stringField(doc, "workspace_id")
	case "recurrence_rules", "recurrence_occurrences":
		inv.Scope = live.ScopeItem
		inv.Resource = "item"
		inv.WorkspaceID = firstString(doc, "workspace_id", "workspaceid")
		inv.ListID = firstString(doc, "list_id", "listid")
		inv.ItemID = firstString(doc, "item_id", "itemid", "target_id", "targetid")
	case "organization_spaces", "organization_folders":
		inv.Scope = live.ScopeWorkspace
		inv.WorkspaceID = firstString(doc, "space_id", "spaceid", "id")
	case "organization_items":
		inv.Scope = live.ScopeItem
		inv.Resource = "item"
		inv.WorkspaceID = stringField(doc, "workspace_id")
		inv.ListID = stringField(doc, "list_id")

		inv.ItemID = stringField(doc, "id")
		if inv.ItemID == "" {
			inv.ItemID = documentKeyString(event.DocumentKey.ID)
		}
	case "organization_lists":
		inv.Scope = live.ScopeList
		inv.Resource = "list"

		inv.WorkspaceID = stringField(doc, "workspace_id")
		if inv.WorkspaceID == "" {
			inv.WorkspaceID = stringField(doc, "space_id")
		}

		inv.ListID = stringField(doc, "id")
	case "organization_field_definitions":
		inv.Scope = live.ScopeList
		inv.ListID = stringField(doc, "list_id")
	case "productivity_dashboards", "saved_views":
		inv.Resource = "dashboard"
		inv.ListID = stringField(doc, "list_id")
	default:
		if listID := stringField(doc, "list_id"); listID != "" {
			inv.Scope = live.ScopeList
			inv.ListID = listID
		} else if workspaceID := stringField(doc, "workspace_id"); workspaceID != "" {
			inv.Scope = live.ScopeWorkspace
			inv.WorkspaceID = workspaceID
		}
	}

	return inv, true
}

func stringField(doc bson.M, key string) string {
	value, _ := doc[key].(string)

	return value
}

func firstString(doc bson.M, keys ...string) string {
	for _, key := range keys {
		if value := stringField(doc, key); value != "" {
			return value
		}
	}

	return ""
}

func uintField(doc bson.M, key string) uint64 {
	switch value := doc[key].(type) {
	case int32:
		if value > 0 {
			return uint64(value)
		}
	case int64:
		if value > 0 {
			return uint64(value)
		}
	case float64:
		if value > 0 {
			return uint64(value)
		}
	}

	return 0
}

func versionField(doc bson.M, key string) int64 {
	value := uintField(doc, key)

	const maxInt64 = uint64(1<<63 - 1)
	if value > maxInt64 {
		return 0
	}

	return int64(value)
}

type ChangeStreamInvalidator struct {
	db      *Database
	handler InvalidationHandler
}

const changeStreamRetryDelay = time.Second

func NewChangeStreamInvalidator(db *Database, handler InvalidationHandler) *ChangeStreamInvalidator {
	return &ChangeStreamInvalidator{db: db, handler: handler}
}

// Run is intended to be attached to the host application's Fx lifecycle. Each
// API replica keeps its own resume token so replicas never steal one another's
// stream position. A lost token or invalidated stream requests a full resync.
func (s *ChangeStreamInvalidator) Run(ctx context.Context) error {
	var token bson.Raw

	for ctx.Err() == nil {
		stream, err := s.openStream(ctx, token)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			s.handler(ctx, live.Event{Scope: live.ScopeOwner, Resource: "resync", Resync: true})

			if isResumeFailure(err) {
				token = nil
			}

			if !waitChangeStreamRetry(ctx) {
				return nil
			}

			continue
		}

		token, err = s.consumeStream(ctx, stream, token)

		_ = stream.Close(ctx)
		if ctx.Err() != nil {
			return nil
		}

		if err != nil {
			s.handler(ctx, live.Event{Scope: live.ScopeOwner, Resource: "resync", Resync: true})

			if isResumeFailure(err) {
				token = nil
			}

			if !waitChangeStreamRetry(ctx) {
				return nil
			}
		}
	}

	return nil
}

func (s *ChangeStreamInvalidator) openStream(
	ctx context.Context,
	token bson.Raw,
) (*mongo.ChangeStream, error) {
	opts := options.ChangeStream().SetFullDocument(options.UpdateLookup)
	if len(token) != 0 {
		opts.SetResumeAfter(token)
	}

	return s.db.DB.Watch(ctx, mongo.Pipeline{}, opts)
}

func (s *ChangeStreamInvalidator) consumeStream(
	ctx context.Context,
	stream *mongo.ChangeStream,
	token bson.Raw,
) (bson.Raw, error) {
	for stream.Next(ctx) {
		var event liveChangeEvent
		if err := stream.Decode(&event); err != nil {
			return token, fmt.Errorf("decode MongoDB invalidation event: %w", err)
		}

		if inv, ok := ProjectInvalidation(event.Namespace.Collection, event); ok {
			s.handler(ctx, inv)
		}

		token = stream.ResumeToken()

		if event.OperationType == "invalidate" {
			s.handler(ctx, live.Event{Scope: live.ScopeOwner, Resource: "resync", Resync: true})

			return nil, nil
		}
	}

	return token, stream.Err()
}

func waitChangeStreamRetry(ctx context.Context) bool {
	timer := time.NewTimer(changeStreamRetryDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func isResumeFailure(err error) bool {
	var commandErr mongo.CommandError
	if errors.As(err, &commandErr) {
		return commandErr.Code == 260 || commandErr.Code == 286 || commandErr.Code == 280
	}

	return false
}
