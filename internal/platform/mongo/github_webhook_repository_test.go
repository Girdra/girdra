package mongo

import (
	"bytes"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/github"
)

func TestGitHubWebhookDocumentPreservesConnectorFanOut(t *testing.T) {
	received := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	document := githubWebhookEventDocumentFromDomain(github.WebhookEvent{
		DeliveryID:     "delivery",
		Event:          "pull_request",
		InstallationID: "42",
		Repository:     "Acme/girdra",
		ConnectorIDs:   []string{"connector-a", "connector-b"},
		Payload:        []byte(`{}`),
		Status:         github.WebhookPending,
		ReceivedAt:     received,
	})

	if len(document.ConnectorIDs) != 2 ||
		document.ConnectorIDs[0] != "connector-a" ||
		document.ConnectorIDs[1] != "connector-b" ||
		!bytes.Equal(document.Payload, []byte(`{}`)) {
		t.Fatalf("webhook document = %#v", document)
	}
}
