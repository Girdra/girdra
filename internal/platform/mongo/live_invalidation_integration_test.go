package mongo

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestChangeStreamInvalidationIntegration(t *testing.T) {
	uri := mongoIntegrationURI(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("connect configured MongoDB: %v", err)
	}

	defer func() { _ = client.Disconnect(context.Background()) }()

	dbName := mongoIntegrationDatabaseName("girdra_live_")

	db := client.Database(dbName)
	defer func() { _ = db.Drop(context.Background()) }()

	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("configured MongoDB is inaccessible: %v", err)
	}

	if err := db.CreateCollection(ctx, "organization_items"); err != nil {
		t.Fatalf("create watched collection: %v", err)
	}

	stream, err := db.Watch(ctx, mongo.Pipeline{bson.D{{Key: "$match", Value: bson.M{
		"ns.coll": "organization_items",
	}}}}, options.ChangeStream().SetFullDocument(options.UpdateLookup))
	if err != nil {
		t.Fatalf("open change stream (MongoDB must support replica-set change streams): %v", err)
	}

	defer func() { _ = stream.Close(context.Background()) }()

	_, err = db.Collection("organization_items").InsertOne(ctx, bson.M{
		"id": "item-1", "owner_id": "owner-1", "workspace_id": "space-1", "list_id": "list-1",
	})
	if err != nil {
		t.Fatalf("insert change-stream fixture: %v", err)
	}

	if !stream.Next(ctx) {
		t.Fatalf("wait for change-stream event: %v", stream.Err())
	}

	var event liveChangeEvent
	if err := stream.Decode(&event); err != nil {
		t.Fatalf("decode change-stream event: %v", err)
	}

	got, ok := ProjectInvalidation(event.Namespace.Collection, event)
	if !ok || got.OwnerID != "owner-1" || got.ItemID != "item-1" {
		t.Fatalf("projected invalidation = %#v, accepted=%v", got, ok)
	}
}
