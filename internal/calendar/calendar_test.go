package calendar

// TestEventsDoNotDependOnFrenchAndCustomStatusNames intentionally uses localized labels to verify that calendar behavior follows status groups.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

// MemoryRepository is an in-memory Repository shared with the HTTP tests.
type MemoryRepository struct{ Values map[string]Feed }

func (r *MemoryRepository) GetFeed(_ context.Context, userID string) (Feed, error) {
	value, ok := r.Values[userID]
	if !ok {
		value = DefaultFeed(userID)
		r.Values[userID] = value
	}

	return value, nil
}

func (r *MemoryRepository) UpdateFeed(ctx context.Context, value Feed, expectedVersion int64) (Feed, error) {
	current, _ := r.GetFeed(ctx, value.UserID)
	if current.Version != expectedVersion {
		return Feed{}, domain.ErrConflict
	}

	value.Version = expectedVersion + 1
	r.Values[value.UserID] = value

	return value, nil
}

func (r *MemoryRepository) FindFeedByTokenHash(_ context.Context, hash string) (Feed, error) {
	for _, value := range r.Values {
		if hash != "" && value.TokenHash == hash {
			return value, nil
		}
	}

	return Feed{}, domain.ErrNotFound
}

type memoryOrganization struct {
	lists map[string]productivity.OrganizationList
	items map[string][]productivity.Item
}

func (o memoryOrganization) GetList(_ context.Context, owner, id string) (productivity.OrganizationList, error) {
	list, ok := o.lists[id]
	if !ok || list.OwnerID != owner {
		return productivity.OrganizationList{}, domain.ErrNotFound
	}

	return list, nil
}

func (o memoryOrganization) ListItems(
	_ context.Context,
	_, listID string,
	f productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	items := []productivity.Item{}

	for _, item := range o.items[listID] {
		if f.Archived != nil && item.IsArchived() != *f.Archived {
			continue
		}

		items = append(items, item)
	}

	return items, nil
}

const owner = "owner@example.test"

func day(value string) *time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}

	return &parsed
}

func fixture() memoryOrganization {
	archivedAt := day("2026-11-01T00:00:00Z")

	return memoryOrganization{
		lists: map[string]productivity.OrganizationList{
			"travaux": {
				ID: "travaux", OwnerID: owner, Name: "Work",
				Statuses: []productivity.ListStatus{
					{Name: "To do", Group: productivity.StatusActive},
					{Name: "Done", Group: productivity.StatusDone},
					{Name: "Canceled", Group: productivity.StatusClosed},
				},
			},
			"courses": {ID: "courses", OwnerID: owner, Name: "Shopping"},
			"ancienne": {
				ID: "ancienne", OwnerID: owner, Name: "Old list",
				Archive: domain.Archive{ArchivedAt: archivedAt},
			},
			"autre": {ID: "autre", OwnerID: "other@example.test", Name: "Other"},
		},
		items: map[string][]productivity.Item{
			"travaux": {
				{
					ID: "a", PublicID: "HS-1", Title: "Paint, living room; floor", Status: "To do",
					DueAt: day("2026-12-03T00:00:00Z"), Version: 4, UpdatedAt: *day("2026-11-20T10:00:00Z"),
				},
				{ID: "b", Title: "Completed", Status: "Done", DueAt: day("2026-12-01T00:00:00Z")},
				{ID: "c", Title: "Canceled", Status: "Canceled", DueAt: day("2026-12-01T00:00:00Z")},
				{ID: "d", Title: "No due date", Status: "To do"},
				{
					ID: "e", Title: "Archived", Status: "To do", DueAt: day("2026-12-01T00:00:00Z"),
					Archive: domain.Archive{ArchivedAt: archivedAt},
				},
				{
					ID: "f", PublicID: "HS-2", Title: "Plumber", Status: "To do",
					DueAt: day("2026-12-02T08:30:00Z"),
				},
				{
					ID: "g", Title: "Completed", Status: "To do", DueAt: day("2026-12-01T00:00:00Z"),
					CompletedAt: day("2026-11-29T00:00:00Z"),
				},
			},
			"courses": {
				{ID: "h", Title: "Bread", Status: "Closed", DueAt: day("2026-12-01T00:00:00Z")},
				{
					ID: "i", Title: "", Status: "Not started",
					Source: &productivity.ResolvedSource{Title: "Box contract", Date: day("2026-12-10T00:00:00Z")},
				},
				{
					ID: "j", Title: "Maintenance done", Status: "Not started",
					Source: &productivity.ResolvedSource{
						Date: day("2026-12-10T00:00:00Z"), StatusGroup: productivity.StatusDone,
					},
				},
			},
			"ancienne": {{ID: "k", Title: "Old", Status: "Not started", DueAt: day("2026-12-01T00:00:00Z")}},
		},
	}
}

func newTestService() (*Service, *MemoryRepository) {
	repository := &MemoryRepository{Values: map[string]Feed{}}

	return NewServiceWith(repository, fixture(), fixedClock{now: *day("2026-11-30T12:00:00Z")}), repository
}

func TestConfigureValidatesListsAndReminders(t *testing.T) {
	service, _ := newTestService()
	ctx := context.Background()

	feed, err := service.GetFeed(ctx, " Owner@Example.test ")
	if err != nil || feed.Active() || len(feed.ListIDs) != 0 || feed.AllDayReminder != AllDayReminderDayBefore {
		t.Fatalf("default feed = %#v, %v", feed, err)
	}

	for name, value := range map[string]Settings{
		"unknown list":   {ListIDs: []string{"inconnue"}, AllDayReminder: "none", TimedReminder: "none"},
		"other owner":    {ListIDs: []string{"autre"}, AllDayReminder: "none", TimedReminder: "none"},
		"archived list":  {ListIDs: []string{"ancienne"}, AllDayReminder: "none", TimedReminder: "none"},
		"duplicate":      {ListIDs: []string{"travaux", " travaux"}, AllDayReminder: "none", TimedReminder: "none"},
		"bad reminder":   {ListIDs: []string{"travaux"}, AllDayReminder: "2-days", TimedReminder: "none"},
		"bad timed":      {ListIDs: []string{"travaux"}, AllDayReminder: "none", TimedReminder: ""},
		"empty list id":  {ListIDs: []string{" "}, AllDayReminder: "none", TimedReminder: "none"},
		"long list id":   {ListIDs: []string{strings.Repeat("x", 201)}, AllDayReminder: "none", TimedReminder: "none"},
		"too many lists": {ListIDs: make([]string, MaxLists+1), AllDayReminder: "none", TimedReminder: "none"},
	} {
		if _, err := service.Configure(ctx, owner, value, 1); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: error = %v, want invalid", name, err)
		}
	}

	feed, err = service.Configure(ctx, owner, Settings{
		ListIDs: []string{
			" travaux",
			"courses",
		},
		AllDayReminder: AllDayReminderSameDay,
		TimedReminder:  TimedReminder1Hour,
	}, 1)
	if err != nil || feed.Version != 2 || strings.Join(feed.ListIDs, ",") != "travaux,courses" {
		t.Fatalf("configured feed = %#v, %v", feed, err)
	}

	if _, err = service.Configure(ctx, owner, Settings{
		AllDayReminder: AllDayReminderNone, TimedReminder: TimedReminderNone,
	}, 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale version error = %v", err)
	}
}

func TestRotateAndRevokeToken(t *testing.T) {
	service, repository := newTestService()
	ctx := context.Background()

	feed, first, err := service.RotateToken(ctx, owner, 1)
	if err != nil || !feed.Active() || !tokenPattern.MatchString(first) || feed.TokenHint != first[len(first)-4:] {
		t.Fatalf("rotate = %#v, %q, %v", feed, first, err)
	}

	if stored := repository.Values[owner]; stored.TokenHash != HashToken(first) ||
		strings.Contains(stored.TokenHash, first) {
		t.Fatalf("stored feed must keep only the token hash: %#v", stored)
	}

	if resolved, err := service.FeedForToken(ctx, first); err != nil || resolved.UserID != owner {
		t.Fatalf("resolve = %#v, %v", resolved, err)
	}

	feed, second, err := service.RotateToken(ctx, owner, feed.Version)
	if err != nil || second == first {
		t.Fatalf("second rotate = %q, %v", second, err)
	}

	if _, err := service.FeedForToken(ctx, first); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("previous token must stop working: %v", err)
	}

	feed, err = service.RevokeToken(ctx, owner, feed.Version)
	if err != nil || feed.Active() || feed.TokenHint != "" || feed.TokenCreatedAt != nil {
		t.Fatalf("revoke = %#v, %v", feed, err)
	}

	for _, token := range []string{second, "", "hcal_short", strings.Repeat("a", 48), first + "x"} {
		if _, err := service.FeedForToken(ctx, token); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("token %q: error = %v, want not found", token, err)
		}
	}
}

func TestEventsKeepOnlyOpenDeadlinesOfActiveChosenLists(t *testing.T) {
	service, _ := newTestService()

	events, err := service.Events(context.Background(), Feed{
		UserID: owner, ListIDs: []string{"courses", "travaux", "ancienne", "disparue"},
	})
	if err != nil {
		t.Fatal(err)
	}

	got := make([]string, 0, len(events))
	for _, event := range events {
		got = append(got, event.UID)
	}

	if strings.Join(got, ",") != "f,a,i" {
		t.Fatalf("events = %v, want f,a,i (sorted by due date)", got)
	}

	if events[0].AllDay || !events[1].AllDay || events[2].Title != "Box contract" || events[1].ListName != "Work" {
		t.Fatalf("unexpected events: %#v", events)
	}
}

func TestRenderPublishesStandardCalendar(t *testing.T) {
	service, _ := newTestService()
	feed := Feed{
		UserID: owner, ListIDs: []string{"travaux"},
		AllDayReminder: AllDayReminderDayBefore, TimedReminder: TimedReminder30Minutes,
	}

	events, err := service.Events(context.Background(), feed)
	if err != nil {
		t.Fatal(err)
	}

	body := string(Render(feed, events, RenderOptions{BaseURL: "https://home.example/", UIDDomain: "home.example"}))

	for _, want := range []string{
		"BEGIN:VCALENDAR\r\nVERSION:2.0\r\n",
		"REFRESH-INTERVAL;VALUE=DURATION:PT1H\r\n",
		"X-PUBLISHED-TTL:PT1H\r\n",
		"UID:a@home.example\r\n",
		"SUMMARY:Paint\\, living room\\; floor\r\n",
		"DTSTART;VALUE=DATE:20261203\r\nDTEND;VALUE=DATE:20261204\r\n",
		"DTSTART:20261202T083000Z\r\nDURATION:PT30M\r\n",
		"URL;VALUE=URI:https://home.example/items/HS-1\r\n",
		"DESCRIPTION:HS-1 · Work\\nhttps://home.example/items/HS-1\r\n",
		"SEQUENCE:4\r\n",
		"TRIGGER:-PT15H\r\n",
		"TRIGGER:-PT30M\r\n",
		"END:VCALENDAR\r\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("calendar misses %q:\n%s", want, body)
		}
	}

	if again := string(
		Render(feed, events, RenderOptions{BaseURL: "https://home.example/", UIDDomain: "home.example"}),
	); again != body {
		t.Fatal("render must be deterministic so the ETag is stable")
	}

	feed.AllDayReminder, feed.TimedReminder = AllDayReminderNone, TimedReminderNone
	if body = string(
		Render(feed, events, RenderOptions{}),
	); strings.Contains(body, "VALARM") ||
		strings.Contains(body, "URL") {
		t.Fatalf("no reminder and no link expected:\n%s", body)
	}
}

func TestAlarmTriggers(t *testing.T) {
	allDay := Event{AllDay: true}
	timed := Event{}

	cases := []struct {
		feed  Feed
		event Event
		want  string
	}{
		{Feed{AllDayReminder: AllDayReminderSameDay}, allDay, "PT9H"},
		{Feed{AllDayReminder: AllDayReminderWeekBefore}, allDay, "-P6DT15H"},
		{Feed{TimedReminder: TimedReminderAtTime}, timed, "PT0S"},
		{Feed{TimedReminder: TimedReminder15Minutes}, timed, "-PT15M"},
		{Feed{TimedReminder: TimedReminder1Hour}, timed, "-PT1H"},
		{Feed{TimedReminder: TimedReminder1Day}, timed, "-P1D"},
	}
	for _, tc := range cases {
		if got := alarmTrigger(tc.feed, tc.event); got != tc.want {
			t.Errorf("trigger(%#v) = %q, want %q", tc.feed, got, tc.want)
		}
	}
}

func TestWriteLineFoldsWithoutSplittingRunes(t *testing.T) {
	var out strings.Builder

	value := "SUMMARY:" + strings.Repeat("\u00e9", 80)
	folded := string(
		Render(
			Feed{},
			[]Event{{UID: "x", Title: strings.Repeat("\u00e9", 80), Due: *day("2026-12-01T00:00:00Z"), AllDay: true}},
			RenderOptions{},
		),
	)

	for _, line := range strings.Split(strings.TrimSuffix(folded, "\r\n"), "\r\n") {
		if len(line) > icsLineMax {
			t.Fatalf("line longer than %d octets: %q", icsLineMax, line)
		}

		out.WriteString(strings.TrimPrefix(line, " "))
	}

	if !strings.Contains(out.String(), value) {
		t.Fatalf("unfolded calendar lost the summary:\n%s", folded)
	}

	if escapeText("a\\b\r\nc\x01") != `a\\b\nc` {
		t.Fatalf("escape = %q", escapeText("a\\b\r\nc\x01"))
	}
}

func TestEventsDoNotDependOnFrenchAndCustomStatusNames(t *testing.T) {
	for name, names := range map[string][3]string{
		"English": {"To do", "Done", "Closed"},
		"French":  {"À faire", "Terminé", "Fermé"},
		"custom":  {"Terminé", "Lune", "Mars"},
	} {
		t.Run(name, func(t *testing.T) {
			organization := memoryOrganization{
				lists: map[string]productivity.OrganizationList{"list": {
					ID: "list", OwnerID: owner, Name: "L", Statuses: []productivity.ListStatus{
						{Name: names[0], Group: productivity.StatusActive},
						{Name: names[1], Group: productivity.StatusDone},
						{Name: names[2], Group: productivity.StatusClosed},
					},
				}},
				items: map[string][]productivity.Item{"list": {
					{ID: "open", Title: "A", Status: names[0], DueAt: day("2026-12-01T00:00:00Z")},
					{ID: "done", Title: "B", Status: names[1], DueAt: day("2026-12-01T00:00:00Z")},
					{ID: "closed", Title: "C", Status: names[2], DueAt: day("2026-12-01T00:00:00Z")},
				}},
			}
			service := NewServiceWith(&MemoryRepository{}, organization, fixedClock{})

			events, err := service.Events(context.Background(), Feed{UserID: owner, ListIDs: []string{"list"}})
			if err != nil || len(events) != 1 || events[0].UID != "open" {
				t.Fatalf("events = %+v, %v", events, err)
			}
		})
	}
}
