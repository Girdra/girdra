package live

import (
	"errors"
	"sync"
	"testing"
)

func TestPublishReplayAndSlowSubscriberDisconnect(t *testing.T) {
	hub := NewHub(2, 1)

	first, err := hub.Publish(Event{
		OwnerID: "owner", Scope: ScopeList, ListID: "list", Resource: "list", Version: 1,
	})
	if err != nil || first.ID == "" {
		t.Fatalf("publish: event=%+v err=%v", first, err)
	}

	sub := hub.Subscribe("owner")
	defer sub.Close()

	if _, err := hub.Publish(Event{
		OwnerID: "owner", Scope: ScopeItem, ItemID: "item", Resource: "item", Version: 2,
	}); err != nil {
		t.Fatal(err)
	}

	if got := <-sub.Events; got.Version != 2 {
		t.Fatalf("event version = %d", got.Version)
	}

	second, _ := hub.Publish(Event{
		OwnerID: "owner", Scope: ScopeItem, ItemID: "item", Resource: "item", Version: 3,
	})

	third, _ := hub.Publish(Event{
		OwnerID: "owner", Scope: ScopeItem, ItemID: "item", Resource: "item", Version: 4,
	})
	if len(first.ID) < 15 || first.ID[14] != '7' || len(second.ID) < 15 || second.ID[14] != '7' ||
		len(third.ID) < 15 || third.ID[14] != '7' {
		t.Fatalf("IDs are not UUID v7: %q, %q, %q", first.ID, second.ID, third.ID)
	}

	replay, resync := hub.Replay("owner", second.ID)
	if resync || len(replay) != 1 || replay[0].ID != third.ID {
		t.Fatalf("replay = %+v, resync=%v", replay, resync)
	}

	if _, resync = hub.Replay("owner", first.ID); !resync {
		t.Fatal("expected expired cursor to request resync")
	}

	for range sub.Events {
	}
}

func TestPublishRejectsIncompleteInvalidation(t *testing.T) {
	hub := NewHub(1, 1)
	if _, err := hub.Publish(Event{OwnerID: "owner", Scope: ScopeList, Version: 1}); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("publish error = %v, want %v", err, ErrInvalidEvent)
	}
}

func TestPublishRejectsIncompleteScope(t *testing.T) {
	hub := NewHub(1, 1)
	for name, event := range map[string]Event{
		"workspace": {OwnerID: "owner", Scope: ScopeWorkspace, Resource: "workspace"},
		"list":      {OwnerID: "owner", Scope: ScopeList, Resource: "list"},
		"item":      {OwnerID: "owner", Scope: ScopeItem, Resource: "item"},
	} {
		if _, err := hub.Publish(event); !errors.Is(err, ErrInvalidEvent) {
			t.Fatalf("%s scope error = %v, want %v", name, err, ErrInvalidEvent)
		}
	}
}

func TestResyncEventBroadcastsToEveryOwner(t *testing.T) {
	hub := NewHub(2, 1)
	ownerA := hub.Subscribe("owner-a")
	ownerB := hub.Subscribe("owner-b")

	defer ownerA.Close()
	defer ownerB.Close()

	if _, err := hub.Publish(Event{Scope: ScopeOwner, Resource: "resync", Resync: true}); err != nil {
		t.Fatal(err)
	}

	for name, subscription := range map[string]*Subscription{"owner-a": ownerA, "owner-b": ownerB} {
		select {
		case event := <-subscription.Events:
			if !event.Resync {
				t.Fatalf("%s received a non-resync event: %+v", name, event)
			}
		default:
			t.Fatalf("%s did not receive the resync event", name)
		}
	}
}

func TestConcurrentPublishKeepsGeneratedIDsInDeliveryOrder(t *testing.T) {
	hub := NewHub(128, 128)

	subscription := hub.Subscribe("owner")
	defer subscription.Close()

	const count = 64

	start := make(chan struct{})

	var group sync.WaitGroup
	group.Add(count)

	for range count {
		go func() {
			defer group.Done()

			<-start

			_, _ = hub.Publish(Event{
				OwnerID: "owner", Scope: ScopeItem, ItemID: "item", Resource: "item",
			})
		}()
	}

	close(start)
	group.Wait()

	seen := make(map[string]struct{}, count)
	previousOccurredAt := subscriptionEventTime(t, <-subscription.Events)
	seen[previousOccurredAt.ID] = struct{}{}

	for range count - 1 {
		event := <-subscription.Events
		if event.OccurredAt.Before(previousOccurredAt.OccurredAt) {
			t.Fatalf("event timestamps reversed: %v then %v", previousOccurredAt.OccurredAt, event.OccurredAt)
		}

		if _, exists := seen[event.ID]; exists {
			t.Fatalf("duplicate event ID %q", event.ID)
		}

		seen[event.ID] = struct{}{}
		previousOccurredAt = event
	}
}

func subscriptionEventTime(t *testing.T, event Event) Event {
	t.Helper()

	if event.ID == "" {
		t.Fatal("concurrent publication returned an empty ID")
	}

	return event
}
