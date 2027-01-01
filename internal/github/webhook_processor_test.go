package github

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

type inboxStub struct {
	mu        sync.Mutex
	pending   []WebhookEvent
	processed []string
	failed    []string
}

func (s *inboxStub) SaveIfAbsent(context.Context, WebhookEvent) (bool, error) { return true, nil }

func (s *inboxStub) ClaimPending(context.Context, time.Time, time.Duration) (WebhookEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.pending) == 0 {
		return WebhookEvent{}, domain.ErrNotFound
	}

	event := s.pending[0]
	s.pending = s.pending[1:]
	event.Attempts++

	return event, nil
}

func (s *inboxStub) MarkProcessed(_ context.Context, id string, _ time.Time) error {
	s.processed = append(s.processed, id)

	return nil
}

func (s *inboxStub) MarkFailed(_ context.Context, id string, _ message.Detail, _ time.Time) error {
	s.failed = append(s.failed, id)

	return nil
}

func (s *inboxStub) List(context.Context, string, string) ([]WebhookEvent, error) { return nil, nil }

type applierStub struct{ events []string }

func (a *applierStub) ApplyGitHubWebhook(_ context.Context, event WebhookEvent) error {
	a.events = append(a.events, event.Event)
	if event.Event == "check_run" {
		return errors.New("transient")
	}

	return nil
}

func TestProcessPendingDrainsTheInboxThroughTheApplier(t *testing.T) {
	inbox := &inboxStub{pending: []WebhookEvent{
		{DeliveryID: "1", Event: "workflow_run"},
		{DeliveryID: "2", Event: "check_run"},
		{DeliveryID: "3", Event: "issues"},
	}}
	applier := &applierStub{}
	processor := &WebhookProcessor{
		events: inbox,
		clock:  func() time.Time { return time.Now().UTC() },
		lease:  time.Minute,
	}
	processor.SetApplier(applier)

	if err := processor.ProcessPending(context.Background()); err == nil {
		t.Fatal("the failing delivery must be reported")
	}

	if len(applier.events) != 3 || len(inbox.processed) != 2 || len(inbox.failed) != 1 || inbox.failed[0] != "2" {
		t.Fatalf("applied = %v processed = %v failed = %v", applier.events, inbox.processed, inbox.failed)
	}
}

type permanentInboxStub struct{ inboxStub }

func (*permanentInboxStub) MarkPermanentlyFailed(context.Context, string, message.Detail, time.Time) error {
	return nil
}

func TestWebhookProcessorReportsTheOutcomeOfEachAttempt(t *testing.T) {
	processor := &WebhookProcessor{
		events: &permanentInboxStub{inboxStub{pending: []WebhookEvent{
			{DeliveryID: "1", Event: "issues"},
			{DeliveryID: "2", Event: "check_run"},
			{DeliveryID: "3", Event: "check_run", Attempts: 4},
		}}},
		clock: func() time.Time { return time.Now().UTC() },
		lease: time.Minute,
	}
	processor.SetApplier(&applierStub{})

	var outcomes []string

	processor.SetObserver(func(outcome string) { outcomes = append(outcomes, outcome) })

	if err := processor.ProcessPending(context.Background()); err == nil {
		t.Fatal("the failing deliveries must be reported")
	}

	if got := strings.Join(outcomes, " "); got != "processed retried failed" {
		t.Fatalf("outcomes = %s", got)
	}
}
