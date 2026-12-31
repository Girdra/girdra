package live

import (
	"errors"
	"testing"
	"time"
)

func TestWakeupHubPublishesSequenceCursor(t *testing.T) {
	hub := NewWakeupHub(1)
	defer hub.Close()

	subscription := hub.Subscribe("owner", "workspace")
	defer subscription.Close()

	if err := hub.Publish(validJournalEvent("owner", "workspace", 42)); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	select {
	case cursor := <-subscription.Events:
		if cursor != 42 {
			t.Fatalf("notification cursor = %d, want 42", cursor)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for journal wakeup")
	}
}

func TestWakeupHubIsolatesByOwnerAndWorkspace(t *testing.T) {
	hub := NewWakeupHub(1)
	defer hub.Close()

	matching := hub.Subscribe("owner-a", "workspace-a")
	otherOwner := hub.Subscribe("owner-b", "workspace-a")
	otherWorkspace := hub.Subscribe("owner-a", "workspace-b")

	defer matching.Close()
	defer otherOwner.Close()
	defer otherWorkspace.Close()

	if err := hub.Publish(validJournalEvent("owner-a", "workspace-a", 1)); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	select {
	case cursor := <-matching.Events:
		if cursor != 1 {
			t.Fatalf("notification cursor = %d, want 1", cursor)
		}
	case <-time.After(time.Second):
		t.Fatal("matching subscriber did not receive wakeup")
	}

	assertNoWakeup(t, otherOwner.Events)
	assertNoWakeup(t, otherWorkspace.Events)
}

func TestWakeupHubDisconnectsSlowSubscriber(t *testing.T) {
	hub := NewWakeupHub(1)
	defer hub.Close()

	slow := hub.Subscribe("owner", "workspace")
	if err := hub.Publish(validJournalEvent("owner", "workspace", 1)); err != nil {
		t.Fatalf("first Publish() error = %v", err)
	}

	if err := hub.Publish(validJournalEvent("owner", "workspace", 2)); err != nil {
		t.Fatalf("second Publish() error = %v", err)
	}

	if cursor := <-slow.Events; cursor != 1 {
		t.Fatalf("buffered cursor = %d, want 1", cursor)
	}

	if _, ok := <-slow.Events; ok {
		t.Fatal("slow subscriber channel remained open")
	}

	healthy := hub.Subscribe("owner", "workspace")
	defer healthy.Close()

	if err := hub.Publish(validJournalEvent("owner", "workspace", 3)); err != nil {
		t.Fatalf("Publish() after disconnect error = %v", err)
	}

	if cursor := <-healthy.Events; cursor != 3 {
		t.Fatalf("healthy subscriber cursor = %d, want 3", cursor)
	}
}

func TestWakeupHubAndSubscriptionCloseAreIdempotent(t *testing.T) {
	hub := NewWakeupHub(1)
	subscription := hub.Subscribe("owner", "workspace")

	subscription.Close()
	subscription.Close()
	hub.Close()
	hub.Close()

	if err := hub.Publish(validJournalEvent("owner", "workspace", 1)); !errors.Is(err, ErrWakeupHubClosed) {
		t.Fatalf("Publish() after Close() error = %v, want %v", err, ErrWakeupHubClosed)
	}

	closedSubscription := hub.Subscribe("owner", "workspace")
	if _, ok := <-closedSubscription.Events; ok {
		t.Fatal("subscription created after hub close has an open channel")
	}

	closedSubscription.Close()
}

func TestWakeupHubRejectsInvalidJournalEvent(t *testing.T) {
	hub := NewWakeupHub(1)
	defer hub.Close()

	if err := hub.Publish(JournalEvent{}); !errors.Is(err, ErrInvalidJournalEvent) {
		t.Fatalf("Publish() error = %v, want %v", err, ErrInvalidJournalEvent)
	}
}

func validJournalEvent(ownerID, workspaceID string, seq uint64) JournalEvent {
	return JournalEvent{
		OwnerID:     ownerID,
		WorkspaceID: workspaceID,
		Seq:         seq,
		Entity:      "item",
		EntityID:    "item-id",
		Operation:   "updated",
		OccurredAt:  time.Now().UTC(),
	}
}

func assertNoWakeup(t *testing.T, events <-chan uint64) {
	t.Helper()

	select {
	case cursor, ok := <-events:
		t.Fatalf("unexpected wakeup cursor %d (open=%v)", cursor, ok)
	default:
	}
}
