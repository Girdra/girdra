package live

import (
	"errors"
	"testing"
	"time"
)

func TestJournalEventValidate(t *testing.T) {
	t.Parallel()

	event := JournalEvent{
		ID: "event-id", OwnerID: "owner", WorkspaceID: "workspace", Seq: 1,
		Entity: "item", EntityID: "item-id", Version: 3, Operation: "updated",
		OccurredAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}

	if err := event.Validate(); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}

	cases := map[string]func(*JournalEvent){
		"missing owner":     func(e *JournalEvent) { e.OwnerID = "" },
		"missing workspace": func(e *JournalEvent) { e.WorkspaceID = "" },
		"zero sequence":     func(e *JournalEvent) { e.Seq = 0 },
		"missing entity":    func(e *JournalEvent) { e.Entity = "" },
		"missing entity id": func(e *JournalEvent) { e.EntityID = "" },
		"unknown operation": func(e *JournalEvent) { e.Operation = "patched" },
		"missing timestamp": func(e *JournalEvent) { e.OccurredAt = time.Time{} },
	}

	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			invalid := event
			change(&invalid)

			if err := invalid.Validate(); !errors.Is(err, ErrInvalidJournalEvent) {
				t.Fatalf("Validate() error = %v, want %v", err, ErrInvalidJournalEvent)
			}
		})
	}
}
