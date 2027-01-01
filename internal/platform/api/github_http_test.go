package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/settings"
)

type webhookConnectorRepository struct {
	values []connector.Connector
}

func (r *webhookConnectorRepository) Get(
	_ context.Context,
	owner, id string,
) (connector.Connector, error) {
	for _, value := range r.values {
		if value.OwnerID == owner && value.ID == id {
			return value, nil
		}
	}

	return connector.Connector{}, domain.ErrNotFound
}

func (r *webhookConnectorRepository) List(
	_ context.Context,
	owner, workspace string,
	archived bool,
) ([]connector.Connector, error) {
	result := make([]connector.Connector, 0)

	for _, value := range r.values {
		if value.OwnerID == owner && value.Workspace == workspace &&
			((value.ArchivedAt != nil) == archived) {
			result = append(result, value)
		}
	}

	return result, nil
}

func (r *webhookConnectorRepository) Create(_ context.Context, value connector.Connector) error {
	r.values = append(r.values, value)

	return nil
}

func (r *webhookConnectorRepository) Save(
	_ context.Context,
	value connector.Connector,
	_ uint64,
) error {
	for index := range r.values {
		if r.values[index].ID == value.ID {
			r.values[index] = value

			return nil
		}
	}

	return domain.ErrNotFound
}

func (r *webhookConnectorRepository) FindByConfig(
	_ context.Context,
	typ, key, value string,
) ([]connector.Connector, error) {
	result := make([]connector.Connector, 0)

	for _, item := range r.values {
		if item.Type == typ && item.Config[key] == value {
			result = append(result, item)
		}
	}

	return result, nil
}

type webhookEventRepository struct {
	deliveries map[string]bool
	values     []github.WebhookEvent
}

func (r *webhookEventRepository) SaveIfAbsent(
	_ context.Context,
	value github.WebhookEvent,
) (bool, error) {
	if r.deliveries[value.DeliveryID] {
		return false, nil
	}

	r.deliveries[value.DeliveryID] = true
	r.values = append(r.values, value)

	return true, nil
}

func TestGitHubWebhookFansOutAndDeduplicatesSignedDelivery(t *testing.T) {
	repository := &webhookConnectorRepository{}

	for _, owner := range []string{"owner-a", "owner-b"} {
		value, err := connector.New(
			owner,
			"",
			connector.ProviderGitHub,
			connector.ProviderGitHub,
			connector.ScopeUser,
			map[string]string{
				"appId":          "1",
				"clientId":       "client",
				"callbackUrl":    "https://girdra.example/api/github/callback",
				"installationId": "42",
				"repositories":   "Acme/girdra",
			},
			map[string]string{"webhookSecret": "secret"},
			fixedClock{}.Now(),
		)
		if err != nil {
			t.Fatal(err)
		}

		value.Status = connector.StatusActive
		repository.values = append(repository.values, value)
	}

	events := &webhookEventRepository{deliveries: map[string]bool{}}
	service := connector.NewService(repository, fixedClock{})

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{
			Settings: settings.RuntimeSettings{
				AuthDisabled:  true,
				SessionSecret: "a secret long enough for secure session cookies",
				Version:       1,
				UpdatedAt:     fixedClock{}.Now(),
			},
		},
		func(h *Handler) {
			h.connectors = service
			h.githubEvents = events
		},
	)
	defer server.Close()

	body := []byte(`{"installation":{"id":42},"repository":{"full_name":"Acme/girdra"}}`)
	signature := webhookSignature(body, "secret")
	send := func(delivery, value string) *http.Response {
		request, err := http.NewRequest(
			http.MethodPost,
			server.URL+"/api/github/webhook",
			strings.NewReader(string(body)),
		)
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("X-Hub-Signature-256", value)
		request.Header.Set("X-GitHub-Delivery", delivery)
		request.Header.Set("X-GitHub-Event", "pull_request")

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}

		return response
	}

	response := send("delivery-1", signature)
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("signed webhook status = %d", response.StatusCode)
	}

	_ = response.Body.Close()

	if len(events.values) != 1 || len(events.values[0].ConnectorIDs) != 2 {
		t.Fatalf("persisted connector fan-out = %#v", events.values)
	}

	response = send("delivery-1", signature)
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("duplicate webhook status = %d", response.StatusCode)
	}

	_ = response.Body.Close()

	if len(events.values) != 1 {
		t.Fatalf("duplicate delivery persisted twice: %d", len(events.values))
	}

	response = send("delivery-2", webhookSignature(body, "wrong"))
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid signature status = %d", response.StatusCode)
	}

	_ = response.Body.Close()
}

func webhookSignature(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)

	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
