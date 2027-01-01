package recurrence

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

func TestDailyIntervalUTC(t *testing.T) {
	r := Rule{
		ID: "r", OwnerID: "owner", WorkspaceID: "workspace", Target: Task, TargetID: "t", ListID: "list",
		Title: "Task", Timezone: "UTC", Strategy: ReuseTask, ItemID: "t", Frequency: Daily, Interval: 2,
		StartAt: time.Date(2026, 1, 1, 9, 0, 0, 0, time.FixedZone("offset", 3600)), Version: 1,
	}

	at, ok := r.OccurrenceStart(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	if !ok || !at.Equal(time.Date(2026, 1, 3, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("got %v, %v", at, ok)
	}
}

func TestRuleRejectsTargetsOutsideRecurrenceContract(t *testing.T) {
	r := Rule{
		ID: "r", OwnerID: "owner", WorkspaceID: "workspace", Target: Target("purchase"),
		TargetID: "target", ListID: "list", Title: "Task", Timezone: "UTC",
		Strategy: ReuseTask, ItemID: "target", Frequency: Daily, Interval: 1,
		StartAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Version: 1,
	}

	if err := r.Validate(); err == nil {
		t.Fatal("recurrence rule accepted a target outside its explicit task/invoice contract")
	}
}

func TestWeeklyAndMonthlyPosition(t *testing.T) {
	weekly := Rule{
		ID:          "w",
		OwnerID:     "owner",
		WorkspaceID: "workspace",
		Target:      Invoice,
		TargetID:    "i",
		ListID:      "list",
		Title:       "Invoice",
		Timezone:    "UTC",
		Strategy:    ReuseTask,
		ItemID:      "i",
		Frequency:   Weekly,
		Interval:    2,
		Weekdays:    []time.Weekday{time.Monday, time.Friday},
		StartAt:     time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC),
		Version:     1,
	}

	at, ok := weekly.OccurrenceStart(time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC))
	if !ok || !at.Equal(time.Date(2026, 1, 9, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("weekly: %v %v", at, ok)
	}

	monthly := Rule{
		ID: "m", OwnerID: "owner", WorkspaceID: "workspace", Target: Task, TargetID: "t", ListID: "list",
		Title: "Task", Timezone: "UTC", Strategy: ReuseTask, ItemID: "t", Frequency: Monthly, Interval: 1,
		Position: &Position{Ordinal: 1, Weekday: time.Monday},
		StartAt:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Version: 1,
	}

	at, ok = monthly.OccurrenceStart(time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC))
	if !ok || !at.Equal(time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("monthly: %v %v", at, ok)
	}
}

func TestShortMonthClampAndBounds(t *testing.T) {
	r := Rule{
		ID: "r", OwnerID: "owner", WorkspaceID: "workspace", Target: Task, TargetID: "t", ListID: "list",
		Title: "Task", Timezone: "UTC", Strategy: ReuseTask, ItemID: "t", Frequency: Monthly, Interval: 1,
		DayOfMonth: 31, StartAt: time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC), Version: 1,
	}

	at, ok := r.OccurrenceStart(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if !ok || !at.Equal(time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("clamp: %v %v", at, ok)
	}

	end := time.Date(2026, 2, 27, 12, 0, 0, 0, time.UTC)

	r.EndAt = &end
	if _, ok := r.OccurrenceStart(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)); ok {
		t.Fatal("occurrence beyond end")
	}
}

func TestYearlyLeapDayAndPauseArchive(t *testing.T) {
	r := Rule{
		ID:          "r",
		OwnerID:     "owner",
		WorkspaceID: "workspace",
		Target:      Invoice,
		TargetID:    "i",
		ListID:      "list",
		Title:       "Invoice",
		Timezone:    "UTC",
		Strategy:    ReuseTask,
		ItemID:      "i",
		Frequency:   Yearly,
		Interval:    1,
		Month:       time.February,
		DayOfMonth:  29,
		StartAt:     time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC),
		Version:     1,
	}

	at, ok := r.OccurrenceStart(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	if !ok || !at.Equal(time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("leap: %v %v", at, ok)
	}

	r.Paused = true
	if _, ok = r.OccurrenceStart(time.Now()); ok {
		t.Fatal("paused rule generated")
	}
}

func TestOccurrenceUsesConfiguredTimezoneAcrossDST(t *testing.T) {
	r := Rule{
		ID:          "r",
		OwnerID:     "owner",
		WorkspaceID: "workspace",
		Target:      Task,
		TargetID:    "t",
		ListID:      "list",
		Title:       "Task",
		Timezone:    "America/New_York",
		Strategy:    ReuseTask,
		ItemID:      "t",
		Frequency:   Daily,
		Interval:    1,
		StartAt:     time.Date(2026, 3, 7, 9, 0, 0, 0, time.FixedZone("EST", -5*60*60)),
		Version:     1,
	}
	at, ok := r.OccurrenceStart(time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC))

	want := time.Date(2026, 3, 8, 13, 0, 0, 0, time.UTC)
	if !ok || !at.Equal(want) {
		t.Fatalf("DST occurrence = %v, %v; want %v", at, ok, want)
	}
}

func TestCustomCalendarAndCountLimit(t *testing.T) {
	start := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)

	r := Rule{
		ID: "r", OwnerID: "owner", WorkspaceID: "workspace", Target: Task, TargetID: "t", ListID: "list",
		Title: "Task", Timezone: "UTC", Strategy: ReuseTask, ItemID: "t", Frequency: Custom, Interval: 1,
		StartAt: start, CalendarDates: []time.Time{start, start.AddDate(0, 0, 5)}, Version: 1, MaxCount: 2,
	}
	if at, ok := r.OccurrenceStart(start.Add(time.Hour)); !ok || !at.Equal(start.AddDate(0, 0, 5)) {
		t.Fatalf("custom next occurrence = %v, %v", at, ok)
	}

	rules := testRuleRepository{rule: r}
	occurrences := &testOccurrenceRepository{count: 2}

	service := NewService(rules, occurrences, testClock{start})
	if _, created, err := service.Generate(context.Background(), r.ID, start); err != nil || created {
		t.Fatalf("maxCount was not enforced: created=%v err=%v", created, err)
	}
}

func TestSaveRecurrenceRuleReplaysConcurrentIdempotentWinner(t *testing.T) {
	now := time.Date(2027, 4, 12, 9, 0, 0, 0, time.UTC)
	winner := Rule{
		ID: "winner", OwnerID: "owner", WorkspaceID: "workspace",
		Target: Task, TargetID: "item", ListID: "maintenance", Title: "Review",
		Timezone: "UTC", Strategy: NewTask, Frequency: Yearly, Interval: 1,
		Month: time.April, DayOfMonth: 12,
		StartAt: now, Version: 1, CreatedAt: now, UpdatedAt: now,
		IdempotencyKey: "maintenance-recurrence-v1:item:2027-04-12",
	}
	repository := idempotentConflictRuleRepository{testRuleRepository{rule: winner}}
	service := NewService(repository, nil, testClock{now})

	request := winner
	request.ID = "loser"
	request.Version = 0
	request.CreatedAt = time.Time{}
	request.UpdatedAt = time.Time{}

	got, err := service.Save(context.Background(), request)
	if err != nil || got.ID != winner.ID || got.IdempotencyKey != winner.IdempotencyKey {
		t.Fatalf("idempotent save = %+v, err=%v", got, err)
	}
}

func TestGenerateForStatusIsIdempotentAndOwnerScoped(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	rule := Rule{
		ID: "r1", OwnerID: "owner", WorkspaceID: "space", Target: Task,
		TargetID: "item", ListID: "list", Title: "Repeat", Timezone: "UTC",
		Strategy: NewTask, TriggerStatus: "Review", Frequency: Daily,
		Interval: 1, StartAt: now, Version: 1,
	}
	rules := testRuleRepository{rule: rule}
	occurrences := &statusOccurrenceRepository{values: map[int64]Occurrence{}}
	service := NewService(rules, occurrences, testClock{now})

	first, created, err := service.GenerateForStatus(context.Background(), "owner", "r1", now)
	if err != nil || !created || first.RuleID != "r1" {
		t.Fatalf("first occurrence = %+v, created=%v, err=%v", first, created, err)
	}

	replayed, created, err := service.GenerateForStatus(context.Background(), "owner", "r1", now)
	if err != nil || created || !replayed.StartAt.Equal(first.StartAt) {
		t.Fatalf("replayed occurrence = %+v, created=%v, err=%v", replayed, created, err)
	}

	if _, _, err = service.GenerateForStatus(
		context.Background(),
		"other",
		"r1",
		now,
	); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("foreign owner error = %v, want not found", err)
	}
}

type statusOccurrenceRepository struct {
	values map[int64]Occurrence
}

func (r *statusOccurrenceRepository) CreateIfAbsent(
	_ context.Context,
	value Occurrence,
) (bool, error) {
	key := value.StartAt.UnixNano()
	if _, exists := r.values[key]; exists {
		return false, nil
	}

	r.values[key] = value

	return true, nil
}

func (*statusOccurrenceRepository) CountByRule(context.Context, string) (int, error) {
	return 0, nil
}

func (*statusOccurrenceRepository) LastByRule(context.Context, string) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func (r *statusOccurrenceRepository) Get(
	_ context.Context,
	ruleID string,
	at time.Time,
) (Occurrence, bool, error) {
	value, exists := r.values[at.UTC().UnixNano()]

	return value, exists && value.RuleID == ruleID, nil
}

type testRuleRepository struct{ rule Rule }

func (r testRuleRepository) Create(context.Context, Rule) error         { return nil }
func (r testRuleRepository) Get(context.Context, string) (Rule, error)  { return r.rule, nil }
func (r testRuleRepository) ListActive(context.Context) ([]Rule, error) { return []Rule{r.rule}, nil }

func (r testRuleRepository) ListByTarget(context.Context, string, Target, string) ([]Rule, error) {
	return []Rule{r.rule}, nil
}
func (r testRuleRepository) Update(context.Context, Rule) error { return nil }

type idempotentConflictRuleRepository struct{ testRuleRepository }

func (idempotentConflictRuleRepository) Create(context.Context, Rule) error {
	return domain.ErrConflict
}

func (r idempotentConflictRuleRepository) GetByIdempotencyKey(
	_ context.Context,
	owner string,
	target Target,
	targetID, key string,
) (Rule, error) {
	if r.rule.OwnerID == owner && r.rule.Target == target &&
		r.rule.TargetID == targetID && r.rule.IdempotencyKey == key {
		return r.rule, nil
	}

	return Rule{}, domain.ErrNotFound
}

type testOccurrenceRepository struct{ count int }

func (r *testOccurrenceRepository) CreateIfAbsent(context.Context, Occurrence) (bool, error) {
	return true, nil
}

func (r *testOccurrenceRepository) CountByRule(context.Context, string) (int, error) {
	return r.count, nil
}

func (r *testOccurrenceRepository) LastByRule(context.Context, string) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

type testClock struct{ now time.Time }

func (c testClock) Now() time.Time { return c.now }

func (r *testOccurrenceRepository) Get(context.Context, string, time.Time) (Occurrence, bool, error) {
	return Occurrence{}, false, nil
}

// A crash after persistence but before Inbox delivery must not skip that occurrence.
type storedOccurrences struct{ records []Occurrence }

func (r *storedOccurrences) Get(_ context.Context, id string, at time.Time) (Occurrence, bool, error) {
	for _, o := range r.records {
		if o.RuleID == id && o.StartAt.Equal(at) {
			return o, true, nil
		}
	}

	return Occurrence{}, false, nil
}

func (r *storedOccurrences) CreateIfAbsent(ctx context.Context, o Occurrence) (bool, error) {
	if _, found, _ := r.Get(ctx, o.RuleID, o.StartAt); found {
		return false, nil
	}

	r.records = append(r.records, o)

	return true, nil
}

func (r *storedOccurrences) CountByRule(_ context.Context, id string) (int, error) {
	count := 0

	for _, o := range r.records {
		if o.RuleID == id {
			count++
		}
	}

	return count, nil
}

func (r *storedOccurrences) LastByRule(_ context.Context, id string) (time.Time, bool, error) {
	var last time.Time
	for _, o := range r.records {
		if o.RuleID == id && o.StartAt.After(last) {
			last = o.StartAt
		}
	}

	return last, !last.IsZero(), nil
}

func TestProcessDueReplaysPersistedOccurrenceAtMaxCount(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	rule := Rule{
		ID:          "r",
		OwnerID:     "owner",
		WorkspaceID: "ws",
		Target:      Task,
		TargetID:    "t",
		ItemID:      "t",
		ListID:      "l",
		Title:       "Task",
		Timezone:    "UTC",
		Strategy:    ReuseTask,
		Frequency:   Daily,
		Interval:    1,
		StartAt:     start,
		Version:     1,
		MaxCount:    1,
	}
	repo := &storedOccurrences{}
	service := NewService(testRuleRepository{rule}, repo, testClock{start})

	failures := 0
	if err := service.ProcessDue(
		context.Background(),
		func(_ context.Context, _ Rule, o Occurrence) error {
			failures++

			return context.Canceled
		},
	); err == nil ||
		failures != 1 {
		t.Fatalf("first delivery: %v, %d", err, failures)
	}

	delivered := 0
	if err := service.ProcessDue(context.Background(), func(_ context.Context, _ Rule, o Occurrence) error {
		delivered++

		if !o.StartAt.Equal(start) {
			t.Errorf("wrong start: %v", o.StartAt)
		}

		return nil
	}); err != nil || delivered != 1 {
		t.Fatalf("replay: %v, %d", err, delivered)
	}

	if len(repo.records) != 1 {
		t.Fatalf("duplicate occurrences: %d", len(repo.records))
	}

	if _, created, err := service.Generate(context.Background(), rule.ID, start); err != nil || created {
		t.Fatalf("replay at max count: %v, %v", created, err)
	}
}

func TestDailyIntervalAcrossDSTUsesLocalCalendar(t *testing.T) {
	loc, _ := time.LoadLocation("America/New_York")
	start := time.Date(2026, 3, 7, 9, 0, 0, 0, loc)
	rule := Rule{
		ID:          "r",
		OwnerID:     "owner",
		WorkspaceID: "ws",
		Target:      Task,
		TargetID:    "t",
		ItemID:      "t",
		ListID:      "l",
		Title:       "Task",
		Timezone:    loc.String(),
		Strategy:    ReuseTask,
		Frequency:   Daily,
		Interval:    2,
		StartAt:     start,
		Version:     1,
	}
	at, ok := rule.OccurrenceStart(start.Add(time.Hour))

	want := time.Date(2026, 3, 9, 9, 0, 0, 0, loc)
	if !ok || !at.Equal(want) {
		t.Fatalf("after DST: %v %v want %v", at, ok, want)
	}
}

func TestGenerateOwnedRejectsOtherOwner(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	rule := Rule{
		ID:          "r",
		OwnerID:     "owner",
		WorkspaceID: "ws",
		Target:      Task,
		TargetID:    "t",
		ItemID:      "t",
		ListID:      "l",
		Title:       "Task",
		Timezone:    "UTC",
		Strategy:    ReuseTask,
		Frequency:   Daily,
		Interval:    1,
		StartAt:     start,
		Version:     1,
	}
	occurrences := &storedOccurrences{}

	service := NewService(testRuleRepository{rule}, occurrences, testClock{start})
	if _, _, err := service.GenerateOwned(context.Background(), "other", rule.ID, start); err == nil {
		t.Fatal("another owner could generate an occurrence")
	}

	if len(occurrences.records) != 0 {
		t.Fatal("unauthorized occurrence was stored")
	}
}

func TestRebindTargetPreservesRuleIdentityAndCursor(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	rule := Rule{
		ID: "r", OwnerID: "owner", WorkspaceID: "ws", Target: Task, TargetID: "old",
		ListID: "list", Title: "Task", Timezone: "UTC", Strategy: NewTask,
		Frequency: Daily, Interval: 1, StartAt: start, Version: 1,
	}
	repository := &rebindRuleRepository{rule: rule}
	service := NewService(repository, &testOccurrenceRepository{}, testClock{start})

	updated, err := service.RebindTarget(context.Background(), "owner", "r", 1, "next")
	if err != nil {
		t.Fatal(err)
	}

	if updated.ID != rule.ID || updated.TargetID != "next" || updated.Version != 2 {
		t.Fatalf("unexpected rebound rule: %+v", updated)
	}

	if repository.rule.TargetID != "next" {
		t.Fatalf("rebound rule was not persisted: %+v", repository.rule)
	}

	if _, err = service.RebindTarget(context.Background(), "owner", "r", 1, "later"); err == nil {
		t.Fatal("stale rule version was accepted")
	}
}

type rebindRuleRepository struct {
	rule Rule
}

func (r *rebindRuleRepository) Create(context.Context, Rule) error { return nil }
func (r *rebindRuleRepository) Get(context.Context, string) (Rule, error) {
	return r.rule, nil
}

func (r *rebindRuleRepository) ListActive(context.Context) ([]Rule, error) {
	return []Rule{r.rule}, nil
}

func (r *rebindRuleRepository) ListByTarget(
	_ context.Context,
	ownerID string,
	target Target,
	targetID string,
) ([]Rule, error) {
	if r.rule.OwnerID != ownerID || r.rule.Target != target || r.rule.TargetID != targetID {
		return nil, nil
	}

	return []Rule{r.rule}, nil
}

func (r *rebindRuleRepository) Update(_ context.Context, rule Rule) error {
	r.rule = rule

	return nil
}

func previewRule(extra func(*Rule)) Rule {
	r := Rule{
		OwnerID: "owner", WorkspaceID: "workspace", Target: Task, TargetID: "t", ListID: "list",
		Title: "Task", Timezone: "UTC", Strategy: NewTask, Frequency: Monthly, Interval: 1,
		DayOfMonth: 31, StartAt: time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC),
	}
	if extra != nil {
		extra(&r)
	}

	return r
}

func TestPreviewHonoursMaxCountEndAndClamp(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	dates, err := Preview(previewRule(nil), from, 4)
	if err != nil || len(dates) != 4 {
		t.Fatalf("preview: %v %v", dates, err)
	}

	want := []time.Time{
		time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 4, 30, 12, 0, 0, 0, time.UTC),
	}
	for i := range want {
		if !dates[i].Equal(want[i]) {
			t.Fatalf("occurrence %d: got %v want %v", i, dates[i], want[i])
		}
	}

	limited := previewRule(func(r *Rule) { r.MaxCount = 2 })
	if dates, _ = Preview(limited, from, 10); len(dates) != 2 {
		t.Fatalf("max count not honoured: %v", dates)
	}

	// the count applies from the start of the rule, not from the requested date
	if dates, _ = Preview(limited, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), 10); len(dates) != 0 {
		t.Fatalf("occurrences past the max count: %v", dates)
	}

	end := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	ended := previewRule(func(r *Rule) { r.EndAt = &end })
	if dates, _ = Preview(ended, from, 10); len(dates) != 2 {
		t.Fatalf("end date not honoured: %v", dates)
	}
}

func TestPreviewIgnoresPauseButRejectsInvalid(t *testing.T) {
	daily := previewRule(func(r *Rule) {
		r.Frequency, r.Interval, r.DayOfMonth, r.Paused = Daily, 3, 0, true
		r.StartAt = time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	})

	dates, err := Preview(daily, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 3)
	if err != nil || len(dates) != 3 || !dates[1].Equal(time.Date(2026, 1, 4, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("paused draft: %v %v", dates, err)
	}

	daily.Interval = 0
	if _, err = Preview(daily, time.Time{}, 3); err == nil {
		t.Fatal("an invalid draft must be refused")
	}
}
