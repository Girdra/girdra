package notification

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type testClock struct{ now time.Time }

func (c testClock) Now() time.Time { return c.now }

func TestNotificationRejectsExternalRoute(t *testing.T) {
	value := Notification{
		ID:       "id",
		UserID:   "owner@example.com",
		Type:     "test",
		Severity: SeverityInfo,
		Title:    "Titre",
		Body:     "Corps",
		Route:    "https://evil.example",
	}
	if err := value.Validate(); err == nil {
		t.Fatal("expected external route to be rejected")
	}
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type occurrenceRepository struct {
	values map[string]Notification
}

func (r *occurrenceRepository) Create(_ context.Context, value Notification) error {
	r.values[value.ID] = value

	return nil
}

func (r *occurrenceRepository) CreateIfAbsent(_ context.Context, value Notification) (bool, error) {
	for _, existing := range r.values {
		if existing.SourceEventID == value.SourceEventID {
			return false, nil
		}
	}

	r.values[value.ID] = value

	return true, nil
}

func (*occurrenceRepository) List(context.Context, string, Filter) ([]Notification, error) {
	return nil, nil
}

func (*occurrenceRepository) MarkRead(context.Context, string, string, time.Time) error {
	return nil
}
func (*occurrenceRepository) MarkAllRead(context.Context, string, time.Time) error { return nil }
func (*occurrenceRepository) Archive(context.Context, string, string, time.Time) error {
	return nil
}
func (*occurrenceRepository) Restore(context.Context, string, string) error { return nil }
func (*occurrenceRepository) Snooze(context.Context, string, string, time.Time) error {
	return nil
}

func (*occurrenceRepository) SetRead(context.Context, string, string, bool, time.Time) error {
	return nil
}

func (*occurrenceRepository) GetPreferences(_ context.Context, userID, workspaceID string) (UserPreferences, error) {
	return DefaultPreferences(userID, workspaceID), nil
}

func (*occurrenceRepository) UpdatePreferences(
	_ context.Context,
	value UserPreferences,
	expected int64,
) (UserPreferences, error) {
	value.Version = expected + 1

	return value, nil
}

func TestUpdatePreferencesValidatesAndAdvancesOptimisticVersion(t *testing.T) {
	service := NewService(&occurrenceRepository{}, testClock{now: time.Now()})
	value := UserPreferences{
		UserID: " OWNER@example.com ", WorkspaceID: " workspace-1 ", Sort: "newest",
		GroupBy: "context", OpenMode: "fullscreen", PrimaryEvents: []string{"mention"},
	}

	updated, err := service.UpdatePreferences(context.Background(), value, 3)
	if err != nil {
		t.Fatal(err)
	}

	if updated.UserID != "owner@example.com" || updated.WorkspaceID != "workspace-1" || updated.Version != 4 {
		t.Fatalf("unexpected normalized preferences: %+v", updated)
	}

	value.Sort = "random"
	if _, err := service.UpdatePreferences(context.Background(), value, 3); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("invalid sort accepted: %v", err)
	}
}

type failingPusher struct {
	calls int
}

func (p *failingPusher) Send(context.Context, string, string, string, string, string) error {
	p.calls++

	return errors.New("push unavailable")
}

func TestNotifyOccurrenceReplayCreatesOnlyOneNotification(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	repository := &occurrenceRepository{values: map[string]Notification{}}
	pusher := &failingPusher{}
	service := NewServiceWithPush(repository, fixedClock{now}, pusher)
	event := RecurrenceOccurrence{
		RuleID: "rule-1", OccurrenceAt: now.Add(-time.Hour), DueAt: now.Add(-time.Hour),
		UserID: "owner@example.com", WorkspaceID: "workspace-1", ItemID: "item-1",
		Title: "Due date", Body: "To do", Route: "/lists",
	}

	first, err := service.NotifyOccurrence(context.Background(), event)
	if err == nil {
		t.Fatal("expected push delivery error")
	}

	replayed, err := service.NotifyOccurrence(context.Background(), event)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}

	if first.ID != replayed.ID || len(repository.values) != 1 {
		t.Fatalf(
			"replay duplicated notification: first=%q replay=%q count=%d",
			first.ID,
			replayed.ID,
			len(repository.values),
		)
	}

	if pusher.calls != maxPushAttempts {
		t.Fatalf("push attempts = %d, want bounded %d", pusher.calls, maxPushAttempts)
	}
}

func TestNotifyOccurrenceWaitsForDueDateAndSnooze(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	repository := &occurrenceRepository{values: map[string]Notification{}}
	service := NewService(repository, fixedClock{now})
	event := RecurrenceOccurrence{
		RuleID: "rule-1", OccurrenceAt: now, DueAt: now.Add(time.Hour), UserID: "owner@example.com",
		WorkspaceID: "workspace-1", ItemID: "item-1",
		Title: "Due date", Body: "To do",
	}

	value, err := service.NotifyOccurrence(context.Background(), event)
	if err != nil || value.ID != "" || len(repository.values) != 0 {
		t.Fatalf("future due date produced notification: value=%+v err=%v", value, err)
	}

	event.DueAt = now.Add(-time.Hour)
	snoozedUntil := now.Add(time.Hour)
	event.SnoozedUntil = &snoozedUntil

	value, err = service.NotifyOccurrence(context.Background(), event)
	if err != nil || value.ID != "" || len(repository.values) != 0 {
		t.Fatalf("snoozed occurrence produced notification: value=%+v err=%v", value, err)
	}
}

func TestNotifyOccurrenceCreatesNotificationForMissedDeadline(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	repository := &occurrenceRepository{values: map[string]Notification{}}
	service := NewService(repository, fixedClock{now})

	value, err := service.NotifyOccurrence(context.Background(), RecurrenceOccurrence{
		RuleID: "rule-1", OccurrenceAt: now.Add(-48 * time.Hour),
		DueAt: now.Add(-24 * time.Hour), UserID: "owner@example.com",
		WorkspaceID: "workspace-1", ItemID: "item-1",
		Title: "Missed due date", Body: "To do",
	})
	if err != nil {
		t.Fatalf("notify missed deadline: %v", err)
	}

	if value.ID == "" || len(repository.values) != 1 {
		t.Fatalf("missed deadline was not persisted: value=%+v", value)
	}
}

func TestNotifyInboxEventIsIdempotentAndKeepsItemContext(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	repository := &occurrenceRepository{values: map[string]Notification{}}
	service := NewService(repository, fixedClock{now})
	event := InboxEvent{
		SourceEventID: "comment:42:mention:owner@example.com",
		UserID:        "OWNER@example.com", Type: "mention", WorkspaceID: "workspace-1",
		ItemID: "item-1", Context: map[string]string{"listId": "list-1"},
		Title: "Mention", Body: "You were mentioned", Route: "/lists?itemId=item-1",
		CreatedAt: now,
	}

	first, err := service.NotifyInboxEvent(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}

	replayed, err := service.NotifyInboxEvent(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}

	if len(repository.values) != 1 || first.ID != replayed.ID {
		t.Fatalf("replay created duplicate: first=%q replay=%q count=%d", first.ID, replayed.ID, len(repository.values))
	}

	if first.Category != "primary" || first.ItemID != "item-1" ||
		first.WorkspaceID != "workspace-1" || first.Context["listId"] != "list-1" {
		t.Fatalf("notification lost category or item context: %+v", first)
	}
}

func TestNotifyInboxEventClassifiesChangesAsOther(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	repository := &occurrenceRepository{values: map[string]Notification{}}

	service := NewService(repository, fixedClock{now})
	for _, eventType := range []string{"status.changed", "field.changed", "assignee.changed", "share", "reaction", "follower.added"} {
		value, err := service.NotifyInboxEvent(context.Background(), InboxEvent{
			SourceEventID: "event-" + eventType, UserID: "owner@example.com",
			Type: eventType, WorkspaceID: "workspace-1", ItemID: "item-1", Title: "Activity", Body: "Context",
		})
		if err != nil {
			t.Fatalf("%s: %v", eventType, err)
		}

		want := "other"
		if eventType == "share" || eventType == "reaction" {
			want = "primary"
		}

		if value.Category != want {
			t.Errorf("%s category = %q, want %q", eventType, value.Category, want)
		}
	}
}

func TestNotificationRouteMustBeAnInternalPath(t *testing.T) {
	valid := []string{"", "/lists", "/lists?itemId=item-1", "/settings/account", "/items/GIR-12#comments"}
	invalid := []string{
		"https://evil.example", "http://evil.example", "//evil.example", `/\evil.example`, "javascript:alert(1)",
		"data:text/html,x", "vbscript:x", "mailto:a@b.example", "lists", "./lists", "/lists\nLocation: x", "/a\x00b",
	}

	for _, route := range valid {
		value := Notification{
			ID:       "id",
			UserID:   "owner@example.com",
			Type:     "test",
			Severity: SeverityInfo,
			Title:    "Titre",
			Body:     "Corps",
			Route:    route,
		}
		if err := value.Validate(); err != nil {
			t.Errorf("route %q was refused: %v", route, err)
		}
	}

	for _, route := range invalid {
		value := Notification{
			ID:       "id",
			UserID:   "owner@example.com",
			Type:     "test",
			Severity: SeverityInfo,
			Title:    "Titre",
			Body:     "Corps",
			Route:    route,
		}
		if err := value.Validate(); err == nil {
			t.Errorf("route %q was accepted", route)
		}
	}
}
