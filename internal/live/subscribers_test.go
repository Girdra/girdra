package live

import "testing"

func TestHubsCountTheirSubscribers(t *testing.T) {
	hub, wakeups := NewHub(4, 2), NewWakeupHub(2)
	first, second := hub.Subscribe("owner-1"), hub.Subscribe("owner-2")
	wakeup := wakeups.Subscribe("owner-1", "space-1")

	if hub.Subscribers() != 2 || wakeups.Subscribers() != 1 {
		t.Fatalf("subscribers = %d and %d, want 2 and 1", hub.Subscribers(), wakeups.Subscribers())
	}

	first.Close()
	first.Close()
	wakeup.Close()

	if hub.Subscribers() != 1 || wakeups.Subscribers() != 0 {
		t.Fatalf("subscribers = %d and %d, want 1 and 0", hub.Subscribers(), wakeups.Subscribers())
	}

	second.Close()
}
