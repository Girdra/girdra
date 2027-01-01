package github

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/message"
)

type WebhookEventStatus string

const (
	WebhookPending    WebhookEventStatus = "pending"
	WebhookProcessing WebhookEventStatus = "processing"
	WebhookProcessed  WebhookEventStatus = "processed"
	WebhookFailed     WebhookEventStatus = "failed"
)

type WebhookEvent struct {
	OwnerID        string
	DeliveryID     string
	Event          string
	InstallationID string
	Repository     string
	ConnectorIDs   []string
	Payload        []byte
	Status         WebhookEventStatus
	Attempts       int
	LastError      message.Detail
	LockedUntil    *time.Time
	ReceivedAt     time.Time
	ProcessedAt    *time.Time
}

type EventRepository interface {
	SaveIfAbsent(context.Context, WebhookEvent) (bool, error)
}

type ProcessingEventRepository interface {
	EventRepository
	ClaimPending(context.Context, time.Time, time.Duration) (WebhookEvent, error)
	MarkProcessed(context.Context, string, time.Time) error
	MarkFailed(context.Context, string, message.Detail, time.Time) error
	List(context.Context, string, string) ([]WebhookEvent, error)
}

type RecentWebhookEventRepository interface {
	ListRecent(context.Context, string, string, string, int64) ([]WebhookEvent, error)
}

// LatestEventRepository reads the last delivery of each repository, keyed by
// the requested repository name. The payload is not loaded.
type LatestEventRepository interface {
	LatestByRepository(
		ctx context.Context,
		owner, connectorID string,
		repositories []string,
	) (map[string]WebhookEvent, error)
}

type PermanentFailureEventRepository interface {
	MarkPermanentlyFailed(context.Context, string, message.Detail, time.Time) error
}

var ErrWebhookEventNotFound = errors.New("GitHub webhook event not found")

func (e WebhookEvent) Validate() error {
	for name, value := range map[string]string{
		"delivery id": e.DeliveryID,
		"event":       e.Event,
	} {
		if strings.TrimSpace(value) == "" {
			return errors.New(name + " is required")
		}
	}

	if len(e.Payload) == 0 {
		return errors.New("payload is required")
	}

	if e.Status != WebhookPending && e.Status != WebhookProcessing &&
		e.Status != WebhookProcessed && e.Status != WebhookFailed {
		return errors.New("invalid webhook event status")
	}

	if e.ReceivedAt.IsZero() || e.ReceivedAt.Location() != time.UTC {
		return errors.New("receivedAt must be UTC")
	}

	return nil
}
