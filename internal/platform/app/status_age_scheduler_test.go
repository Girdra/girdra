package app

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/workflow"
)

func TestStatusAgeOccurrenceIdentityIsStableForOneStatusDuration(t *testing.T) {
	item := productivity.Item{
		ID: "item-1", ListID: "list-1", Status: "En cours",
		StatusChangedAt: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC),
	}

	first := statusAgeOccurrenceIdentity(item, 3)
	if got := statusAgeOccurrenceIdentity(item, 3); got != first {
		t.Fatalf("identity changed on replay: %q != %q", got, first)
	}

	if got := statusAgeOccurrenceIdentity(item, 4); got == first {
		t.Fatal("different thresholds share an occurrence identity")
	}

	item.StatusChangedAt = item.StatusChangedAt.Add(time.Minute)
	if got := statusAgeOccurrenceIdentity(item, 3); got == first {
		t.Fatal("different status-entry timestamps share an occurrence identity")
	}
}

func TestStatusAgeInputsExposeKnownTypedItemVariables(t *testing.T) {
	enteredAt := time.Date(2026, 11, 1, 12, 0, 0, 0, time.FixedZone("offset", 3600))
	item := productivity.Item{
		ID: "item-1", Version: 7, StatusChangedAt: enteredAt,
	}

	inputs := statusAgeInputs(item)
	if got := inputs["itemId"].Literal; got != "item-1" {
		t.Fatalf("itemId = %#v", got)
	}

	if got := inputs["itemVersion"].Literal; got != float64(7) {
		t.Fatalf("itemVersion = %#v", got)
	}

	if got := inputs["statusChangedAt"].Literal; got != enteredAt.UTC() {
		t.Fatalf("statusChangedAt = %#v, want UTC %v", got, enteredAt.UTC())
	}

	if got := inputs["title"].Type; got != workflow.String {
		t.Fatalf("title type = %q", got)
	}
}
