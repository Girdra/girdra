package mongo

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestOrganizationItemIdempotencyKeyIsUniquePerOwnerAndList(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if err := db.ensureIndexes(ctx); err != nil {
		t.Fatalf("ensure startup indexes: %v", err)
	}

	now := time.Now().UTC()

	repository := NewProductivityRepository(db)
	if err := repository.CreateOrganizationList(ctx, productivity.OrganizationList{
		ID: "idempotency-list", OwnerID: "idempotency-owner", Name: "Idempotency",
		Domain: "tasks", SpaceID: "idempotency-workspace", Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create organization list: %v", err)
	}

	first := productivity.Item{
		ID: "item-idempotency-1", PublicID: "HS-9001", OwnerID: "idempotency-owner",
		ListID: "idempotency-list", Type: "task", Title: "Review the boiler",
		Version: 1, IdempotencyKey: "maintenance-plan-key", CreatedAt: now, UpdatedAt: now,
	}
	if err := repository.CreateItem(ctx, first); err != nil {
		t.Fatalf("create first item: %v", err)
	}

	second := first
	second.ID = "item-idempotency-2"
	second.PublicID = "HS-9002"

	second.Title = "Another task"
	if err := repository.CreateItem(ctx, second); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate idempotency key error = %v, want conflict", err)
	}

	stored, err := repository.GetItemByIdempotencyKey(
		ctx,
		first.OwnerID,
		first.ListID,
		first.IdempotencyKey,
	)
	if err != nil || stored.ID != first.ID {
		t.Fatalf("idempotent item = %+v, err=%v", stored, err)
	}
}

func TestOrganizationItemListReadUsesOwnerListOrderIndex(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if err := db.ensureIndexes(ctx); err != nil {
		t.Fatalf("ensure startup indexes: %v", err)
	}

	documents := make([]any, 512)
	for index := range documents {
		documents[index] = bson.M{
			"id":          fmt.Sprintf("item-%04d", index),
			"owner_id":    "index-test-owner",
			"list_id":     "index-test-list",
			"type":        "task",
			"order":       index,
			"archived_at": nil,
		}
	}

	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, documents); err != nil {
		t.Fatalf("seed temporary test collection: %v", err)
	}

	var explain bson.M

	command := bson.D{
		{Key: "explain", Value: bson.D{
			{Key: "find", Value: "organization_items"},
			{Key: "filter", Value: bson.M{
				"owner_id": "index-test-owner",
				"list_id":  "index-test-list",
				"type":     bson.M{"$ne": "resource"},
			}},
			{Key: "sort", Value: bson.D{{Key: "order", Value: 1}, {Key: "id", Value: 1}}},
		}},
		{Key: "verbosity", Value: "executionStats"},
	}
	if err := db.DB.RunCommand(ctx, command).Decode(&explain); err != nil {
		t.Fatalf("explain organization item list read: %v", err)
	}

	const expectedIndex = "owner_id_1_list_id_1_order_1_id_1"

	plan := fmt.Sprintf("%#v", explain["queryPlanner"])
	if !strings.Contains(plan, expectedIndex) {
		t.Fatalf("winning plan does not use %q: %+v", expectedIndex, explain["queryPlanner"])
	}

	var stats struct {
		NReturned         int64 `bson:"nReturned"`
		TotalKeysExamined int64 `bson:"totalKeysExamined"`
		TotalDocsExamined int64 `bson:"totalDocsExamined"`
		ExecutionTimeMS   int64 `bson:"executionTimeMillis"`
	}
	if err := decodeBSONValue(explain["executionStats"], &stats); err != nil {
		t.Fatalf("executionStats missing from explain: %+v", explain)
	}

	t.Logf(
		"organization item list explain: nReturned=%v keysExamined=%v docsExamined=%v executionTimeMillis=%v",
		stats.NReturned, stats.TotalKeysExamined, stats.TotalDocsExamined, stats.ExecutionTimeMS,
	)
}
