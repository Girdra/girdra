package mongo

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestQueueDepthsAndReadinessIntegration(t *testing.T) {
	client, err := mongo.Connect(options.Client().ApplyURI(mongoIntegrationURI(t)))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = client.Disconnect(context.Background()) }()

	db := &Database{
		Client: client,
		DB:     &safeDatabase{Database: client.Database(mongoIntegrationDatabaseName("girdra_queues_"))},
	}
	defer func() { _ = db.DB.Drop(context.Background()) }()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	if err := db.Ready(ctx); err != nil {
		t.Fatalf("ready: %v", err)
	}

	for collection, statuses := range map[string][]string{
		"jobs":                  {"queued", "queued", "dead_letter", "sent"},
		"github_webhook_events": {"pending", "processed", "failed"},
	} {
		for _, status := range statuses {
			if _, err := db.DB.Collection(collection).InsertOne(ctx, bson.M{"status": status}); err != nil {
				t.Fatal(err)
			}
		}
	}

	depths, err := db.QueueDepths(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []struct {
		queue, status string
		count         int64
	}{
		{"jobs", "queued", 2},
		{"jobs", "sending", 0},
		{"jobs", "dead_letter", 1},
		{"mail", "queued", 0},
		{"github_webhooks", "pending", 1},
		{"github_webhooks", "failed", 1},
	} {
		if got, ok := depths[want.queue][want.status]; !ok || got != want.count {
			t.Errorf("%s/%s = %d (present: %t), want %d", want.queue, want.status, got, ok, want.count)
		}
	}

	if _, ok := depths["jobs"]["sent"]; ok {
		t.Error("finished entries must not be counted")
	}
}

func TestReadyFailsWithinItsDeadlineWithoutDatabase(t *testing.T) {
	client, err := mongo.Connect(options.Client().ApplyURI("mongodb://127.0.0.1:1/?directConnection=true"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = client.Disconnect(context.Background()) }()

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	started := time.Now()

	if err := (&Database{Client: client}).Ready(ctx); err == nil {
		t.Fatal("an unreachable database must not be ready")
	}

	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("the check took %s", elapsed)
	}
}
