package mongo

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
)

func TestGitHubWebhookRepositoryReadsTheLastEventPerRepository(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if err := db.ensureIndexes(ctx); err != nil {
		t.Fatal(err)
	}

	repository := NewGitHubWebhookRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)

	for _, value := range []github.WebhookEvent{
		{DeliveryID: "old", OwnerID: "owner", Repository: "Acme/girdra", ReceivedAt: now.Add(-time.Hour)},
		{DeliveryID: "last", OwnerID: "owner", Repository: "Acme/Girdra", ReceivedAt: now},
		{DeliveryID: "no-owner", Repository: "acme/legacy", ReceivedAt: now},
		{DeliveryID: "other-owner", OwnerID: "other", Repository: "acme/girdra", ReceivedAt: now.Add(time.Hour)},
	} {
		value.Event, value.Payload, value.Status = "push", []byte(`{}`), github.WebhookProcessed
		value.ConnectorIDs = []string{"connector"}

		if _, err := repository.SaveIfAbsent(ctx, value); err != nil {
			t.Fatal(err)
		}
	}

	values, err := repository.LatestByRepository(
		ctx, "owner", "connector", []string{"acme/girdra", "acme/legacy", "acme/silent"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(values) != 2 || values["acme/girdra"].DeliveryID != "last" ||
		values["acme/legacy"].DeliveryID != "no-owner" || len(values["acme/girdra"].Payload) != 0 {
		t.Fatalf("last events = %+v", values)
	}

	values, err = repository.LatestByRepository(ctx, "owner", "another-connector", []string{"acme/girdra"})
	if err != nil || len(values) != 0 {
		t.Fatalf("events of another connector = %+v err = %v", values, err)
	}
}
