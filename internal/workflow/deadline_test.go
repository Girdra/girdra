package workflow

import (
	"context"
	"testing"
	"time"
)

func TestDeadlineAdapterDispatchesOnlyDueMatchingWorkflowsIdempotently(t *testing.T) {
	w := validWorkflow()
	w.Triggers = []Trigger{{Kind: Deadline, Source: "task", Event: "due"}}
	w.Variables = nil
	w.Actions[0].Parameters = map[string]Value{"text": {Type: String, Literal: "Due date"}}
	repository := &memoryRepository{workflow: w, executions: map[string]Execution{}}
	calls := 0
	service := NewService(
		repository,
		ToolRegistryMap{"notify": toolFunc(func(context.Context, ToolRequest) (any, error) {
			calls++

			return "ok", nil
		})},
	)
	adapter := NewDeadlineAdapter(service)
	due := time.Date(2026, 5, 3, 12, 0, 0, 0, time.FixedZone("offset", 2*60*60))
	input := DeadlineOccurrence{
		OwnerID: "owner", WorkspaceID: "space", Source: "task", Event: "due",
		ItemID: "item-1", Identity: "task/item-1/due-v1", DueAt: due,
	}

	now := due.Add(time.Hour).UTC()
	if err := adapter.Dispatch(context.Background(), input, now); err != nil {
		t.Fatal(err)
	}

	if err := adapter.Dispatch(context.Background(), input, now); err != nil {
		t.Fatal(err)
	}

	if calls != 1 {
		t.Fatalf("tool called %d times, want once", calls)
	}

	if len(repository.executions) != 1 {
		t.Fatalf("expected one stable execution, got %+v", repository.executions)
	}

	for _, execution := range repository.executions {
		if execution.OccurrenceKey == "" {
			t.Fatalf("execution has no occurrence identity: %+v", execution)
		}
	}
}

func TestStatusAgeTriggerMatchesStatusLocationAndDeclarativeConditions(t *testing.T) {
	candidate := Workflow{Triggers: []Trigger{{
		Kind: StatusAge, Source: "productivity", Event: "status_age",
		Status: "En cours", Days: 7, LocationID: "list-1",
		Conditions: []Condition{{Field: "type", Equals: "task"}},
	}}}

	occurrence := DeadlineOccurrence{
		Source: "productivity", Event: "status_age", Status: "En cours",
		LocationID: "list-1", AgeDays: 7, Attributes: map[string]string{"type": "task"},
	}
	if !matchesStatusAge(candidate, occurrence) {
		t.Fatal("matching status-age occurrence was rejected")
	}

	occurrence.Attributes["type"] = "note"
	if matchesStatusAge(candidate, occurrence) {
		t.Fatal("occurrence with a nonmatching condition was accepted")
	}

	occurrence.Attributes["type"] = "task"

	occurrence.LocationID = "list-2"
	if matchesStatusAge(candidate, occurrence) {
		t.Fatal("occurrence from another location was accepted")
	}
}

func TestDeadlineAdapterSkipsFutureOccurrence(t *testing.T) {
	w := validWorkflow()
	w.Triggers = []Trigger{{Kind: Deadline, Source: "task", Event: "due"}}
	repository := &memoryRepository{workflow: w, executions: map[string]Execution{}}
	adapter := NewDeadlineAdapter(NewService(repository, ToolRegistryMap{}))
	now := time.Now().UTC()

	err := adapter.Dispatch(context.Background(), DeadlineOccurrence{
		OwnerID: "owner", WorkspaceID: "space", Source: "task", Event: "due",
		ItemID: "item", Identity: "task/item/due-v1", DueAt: now.Add(time.Minute),
	}, now)
	if err != nil || len(repository.executions) != 0 {
		t.Fatalf("future deadline dispatched: err=%v executions=%v", err, repository.executions)
	}
}

type deadlinePage struct {
	items         []DeadlineOccurrence
	next          string
	more          bool
	observedAt    *time.Time
	releaseSecond bool
}

func (p deadlinePage) ListDeadlines(
	_ context.Context,
	cursor string,
	limit int,
	now time.Time,
) ([]DeadlineOccurrence, string, bool, error) {
	if p.observedAt != nil {
		*p.observedAt = now
	}

	if p.releaseSecond && len(p.items) > 1 {
		p.items[1].Inputs = map[string]Value{"subject": {Type: String, Literal: "ok"}}
	}

	return p.items, p.next, p.more, nil
}

func TestPollDeadlinesRejectsUnboundedPage(t *testing.T) {
	adapter := NewDeadlineAdapter(NewService(&memoryRepository{executions: map[string]Execution{}}, ToolRegistryMap{}))
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.FixedZone("offset", 3600))

	next, more, err := adapter.PollDeadlines(context.Background(), deadlinePage{
		items: make([]DeadlineOccurrence, 2), next: "next", more: true,
	}, "same", 1, now)
	if err == nil || next != "same" || more {
		t.Fatalf("invalid page accepted: cursor=%q more=%v err=%v", next, more, err)
	}
}

func TestPollDeadlinesRejectsNonAdvancingPageWithMore(t *testing.T) {
	adapter := NewDeadlineAdapter(NewService(&memoryRepository{executions: map[string]Execution{}}, ToolRegistryMap{}))
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.FixedZone("offset", 3600))

	next, more, err := adapter.PollDeadlines(context.Background(), deadlinePage{
		next: "same", more: true,
	}, "same", 1, now)
	if err == nil || next != "same" || more {
		t.Fatalf("non-advancing page accepted: cursor=%q more=%v err=%v", next, more, err)
	}
}

func TestPollDeadlinesPassesUTCInstantAndRejectsNonAdvancingFinalPage(t *testing.T) {
	adapter := NewDeadlineAdapter(NewService(
		&memoryRepository{executions: map[string]Execution{}},
		ToolRegistryMap{},
	))
	observedAt := time.Time{}
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.FixedZone("offset", 3600))
	occurrence := DeadlineOccurrence{
		OwnerID: "owner", WorkspaceID: "space", Source: "task", Event: "due",
		ItemID: "item", Identity: "task/item/due-v1", DueAt: now.Add(-time.Hour),
	}

	next, more, err := adapter.PollDeadlines(context.Background(), deadlinePage{
		items:      []DeadlineOccurrence{occurrence},
		next:       "cursor",
		observedAt: &observedAt,
	}, "cursor", 1, now)
	if err == nil || next != "cursor" || more {
		t.Fatalf("non-advancing final page accepted: cursor=%q more=%v err=%v", next, more, err)
	}

	if !observedAt.Equal(now.UTC()) {
		t.Fatalf("source received %v, want %v", observedAt, now.UTC())
	}

	if observedAt.Location() != time.UTC {
		t.Fatalf("source received location %v, want UTC", observedAt.Location())
	}
}

func TestPollDeadlinesRejectsFuturePageWithoutAdvancing(t *testing.T) {
	adapter := NewDeadlineAdapter(NewService(
		&memoryRepository{executions: map[string]Execution{}},
		ToolRegistryMap{},
	))
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	next, more, err := adapter.PollDeadlines(context.Background(), deadlinePage{
		items: []DeadlineOccurrence{{
			OwnerID: "owner", WorkspaceID: "space", Source: "task", Event: "due",
			ItemID: "future", Identity: "task/future/due-v1", DueAt: now.Add(time.Hour),
		}},
		next: "next",
	}, "cursor", 1, now)
	if err == nil || next != "cursor" || more {
		t.Fatalf("future page advanced: cursor=%q more=%v err=%v", next, more, err)
	}
}

func TestPollDeadlinesRejectsNonEmptyPageWithoutCursor(t *testing.T) {
	adapter := NewDeadlineAdapter(NewService(
		&memoryRepository{executions: map[string]Execution{}},
		ToolRegistryMap{},
	))
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	next, more, err := adapter.PollDeadlines(context.Background(), deadlinePage{
		items: []DeadlineOccurrence{{
			OwnerID: "owner", WorkspaceID: "space", Source: "task", Event: "due",
			ItemID: "item", Identity: "task/item/due-v1", DueAt: now.Add(-time.Hour),
		}},
	}, "cursor", 1, now)
	if err == nil || next != "cursor" || more {
		t.Fatalf("non-empty page without cursor accepted: cursor=%q more=%v err=%v", next, more, err)
	}
}

func TestPollDeadlinesAdvancesValidPage(t *testing.T) {
	adapter := NewDeadlineAdapter(NewService(
		&memoryRepository{executions: map[string]Execution{}},
		ToolRegistryMap{},
	))
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	next, more, err := adapter.PollDeadlines(context.Background(), deadlinePage{
		next: "next",
	}, "cursor", 1, now)
	if err != nil || next != "next" || more {
		t.Fatalf("valid page did not advance: cursor=%q more=%v err=%v", next, more, err)
	}
}

func TestPollDeadlinesRetriesPageAfterPartialFailureIdempotently(t *testing.T) {
	w := validWorkflow()
	w.Triggers = []Trigger{{Kind: Deadline, Source: "task", Event: "due"}}
	repository := &memoryRepository{workflow: w, executions: map[string]Execution{}}
	calls := 0
	adapter := NewDeadlineAdapter(NewService(
		repository,
		ToolRegistryMap{"notify": toolFunc(func(context.Context, ToolRequest) (any, error) {
			calls++

			return "ok", nil
		})},
	))
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	page := &deadlinePage{items: []DeadlineOccurrence{
		{
			OwnerID: "owner", WorkspaceID: "space", Source: "task", Event: "due",
			ItemID: "first", Identity: "task/first/due-v1", DueAt: now.Add(-time.Hour),
			Inputs: map[string]Value{"subject": {Type: String, Literal: "ok"}},
		},
		{
			OwnerID: "owner", WorkspaceID: "space", Source: "task", Event: "due",
			ItemID: "second", Identity: "task/second/due-v1", DueAt: now.Add(-time.Hour),
		},
	}, next: "next"}

	next, more, err := adapter.PollDeadlines(context.Background(), page, "cursor", 2, now)
	if err == nil || next != "cursor" || more {
		t.Fatalf("partial failure advanced: cursor=%q more=%v err=%v", next, more, err)
	}

	next, more, err = adapter.PollDeadlines(context.Background(), page, "cursor", 2, now)
	if err == nil || next != "cursor" || more {
		t.Fatalf("retry after failure advanced: cursor=%q more=%v err=%v", next, more, err)
	}

	if calls != 1 {
		t.Fatalf("successful occurrence was not deduplicated on retry: calls=%d", calls)
	}

	page.releaseSecond = true

	next, more, err = adapter.PollDeadlines(context.Background(), page, "cursor", 2, now)
	if err != nil || next != "next" || more {
		t.Fatalf("retry after source recovery did not advance: cursor=%q more=%v err=%v", next, more, err)
	}

	if calls != 2 {
		t.Fatalf("recovered occurrence was not executed once: calls=%d", calls)
	}
}
