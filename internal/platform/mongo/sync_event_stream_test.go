package mongo

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/live"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type syncEventPublisherFake struct {
	events chan live.JournalEvent
}

func (p syncEventPublisherFake) Publish(event live.JournalEvent) error {
	p.events <- event

	return nil
}

func TestSyncEventChangeDecodesExplicitJournalDocument(t *testing.T) {
	event := live.JournalEvent{
		ID: "event-1", OwnerID: "owner-1", WorkspaceID: "workspace-1", Seq: 1,
		Entity: "item", EntityID: "item-1", Version: 2, Operation: "updated",
		ClientMutationID: "mutation-1", OccurredAt: time.Date(2026, 12, 12, 21, 0, 0, 0, time.UTC),
	}

	raw, err := bson.Marshal(bson.M{
		"operationType": "insert",
		"fullDocument":  journalEventDocument(event),
	})
	if err != nil {
		t.Fatal(err)
	}

	var change syncEventChange
	if err = bson.Unmarshal(raw, &change); err != nil {
		t.Fatal(err)
	}

	got := change.FullDocument.Event.event()
	if got.ID != event.ID || got.OwnerID != event.OwnerID || got.ClientMutationID != event.ClientMutationID ||
		!got.OccurredAt.Equal(event.OccurredAt) {
		t.Fatalf("change stream event decode = %+v, want %+v", got, event)
	}
}

func TestSyncEventStreamerIntegration(t *testing.T) {
	uri := mongoIntegrationURI(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("connect configured MongoDB: %v", err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()

	db := client.Database(mongoIntegrationDatabaseName("girdra_sync_stream_"))
	defer func() { _ = db.Drop(context.Background()) }()

	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("configured MongoDB is inaccessible: %v", err)
	}

	if err := db.CreateCollection(ctx, "sync_events"); err != nil {
		t.Fatalf("create journal collection: %v", err)
	}

	published := make(chan live.JournalEvent, 1)
	streamer := &SyncEventStreamer{
		collection: &safeCollection{Collection: db.Collection("sync_events")},
		publisher:  syncEventPublisherFake{events: published},
	}

	stream, err := streamer.open(ctx, nil)
	if err != nil {
		t.Fatalf("open sync journal change stream (replica set required): %v", err)
	}

	consumeCtx, stopConsumer := context.WithCancel(ctx)
	consumerDone := make(chan struct{})

	defer func() {
		stopConsumer()
		<-consumerDone

		_ = stream.Close(context.Background())
	}()

	go func() {
		defer close(consumerDone)

		_, _ = streamer.consume(consumeCtx, stream, nil)
	}()

	event := live.JournalEvent{
		ID: "event-1", OwnerID: "owner-1", WorkspaceID: "workspace-1", Seq: 1,
		Entity: "item", EntityID: "item-1", Version: 2, Operation: "updated",
		OccurredAt: time.Now().UTC(),
	}
	if _, err := db.Collection("sync_events").InsertOne(ctx, journalEventDocument(event)); err != nil {
		t.Fatalf("insert committed journal event: %v", err)
	}

	select {
	case got := <-published:
		if got.OwnerID != event.OwnerID || got.WorkspaceID != event.WorkspaceID ||
			got.Seq != event.Seq || got.EntityID != event.EntityID {
			t.Fatalf("published cursor record = %#v, want %#v", got, event)
		}
	case <-ctx.Done():
		t.Fatalf("wait for published journal cursor: %v", ctx.Err())
	}
}

func TestSyncEventChangeFilterIncludesOnlyInsertOperationsForJournal(t *testing.T) {
	pipeline := syncEventStreamPipeline()

	encoded, err := bson.MarshalExtJSON(pipeline[0], false, false)
	if err != nil {
		t.Fatalf("encode change-stream filter: %v", err)
	}

	if got := string(encoded); !containsAll(got, `"operationType":"insert"`, `"ns.coll":"sync_events"`) {
		t.Fatalf("change-stream filter = %s", got)
	}
}

func containsAll(value string, fragments ...string) bool {
	for _, fragment := range fragments {
		if !strings.Contains(value, fragment) {
			return false
		}
	}

	return true
}
