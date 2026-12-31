// Package recurrence contains server-side recurrence rules shared by task and
// invoice workflows. It deliberately has no dependency on notification/Inbox.
package recurrence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"girdra.dev/girdra/internal/domain"
)

type Frequency string

const (
	Daily   Frequency = "daily"
	Weekly  Frequency = "weekly"
	Monthly Frequency = "monthly"
	Yearly  Frequency = "yearly"
	Custom  Frequency = "custom"
)

type Target string

const (
	Task    Target = "task"
	Invoice Target = "invoice"
)

type Strategy string

const (
	ReuseTask Strategy = "reuse_task"
	NewTask   Strategy = "new_task"
)

type Position struct {
	Ordinal int // 1..4, or -1 for last
	Weekday time.Weekday
}

// Rule is immutable in identity and optimistically versioned on every change.
// Dates are instants normalized to UTC; weekdays and calendar dates are
// interpreted in UTC, not in the client's presentation timezone.
type Rule struct {
	ID             string
	OwnerID        string
	WorkspaceID    string
	Target         Target
	TargetID       string
	ItemID         string
	ListID         string
	Title          string
	Body           string
	Route          string
	Timezone       string
	Strategy       Strategy
	NextStatus     string
	TriggerStatus  string
	Frequency      Frequency
	Interval       int
	Weekdays       []time.Weekday
	DayOfMonth     int
	Position       *Position
	Month          time.Month // yearly date/position
	CalendarDates  []time.Time
	StartAt        time.Time
	EndAt          *time.Time
	MaxCount       int
	Paused         bool
	Version        uint64
	ArchivedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	IdempotencyKey string `json:"-"`
}

func (r Rule) Validate() error {
	if r.ID == "" || r.OwnerID == "" || r.WorkspaceID == "" || r.TargetID == "" ||
		r.ListID == "" || r.Title == "" || (r.Target != Task && r.Target != Invoice) ||
		r.Interval < 1 || r.StartAt.IsZero() || r.Version == 0 {
		return fmt.Errorf("%w: invalid recurrence identity, interval, start, or version", domain.ErrInvalid)
	}

	if r.IdempotencyKey != "" &&
		(strings.TrimSpace(r.IdempotencyKey) != r.IdempotencyKey || len(r.IdempotencyKey) > 200) {
		return fmt.Errorf("%w: invalid recurrence idempotency key", domain.ErrInvalid)
	}

	if r.Strategy != ReuseTask && r.Strategy != NewTask ||
		r.Strategy == ReuseTask && r.ItemID == "" ||
		r.Strategy == NewTask && r.ItemID != "" {
		return fmt.Errorf("%w: recurrence strategy and target are inconsistent", domain.ErrInvalid)
	}

	if r.TriggerStatus != "" && (r.Target != Task || r.Strategy != NewTask) {
		return fmt.Errorf("%w: status-triggered recurrence requires a new task", domain.ErrInvalid)
	}

	if _, err := time.LoadLocation(r.Timezone); err != nil {
		return fmt.Errorf("%w: invalid recurrence timezone", domain.ErrInvalid)
	}

	if r.EndAt != nil && !r.EndAt.After(r.StartAt) {
		return fmt.Errorf("%w: recurrence end must be after start", domain.ErrInvalid)
	}

	if r.MaxCount < 0 {
		return fmt.Errorf("%w: max occurrences cannot be negative", domain.ErrInvalid)
	}

	if err := r.validateFrequency(); err != nil {
		return err
	}

	if r.Position != nil && (r.Position.Weekday < time.Sunday ||
		r.Position.Weekday > time.Saturday ||
		(r.Position.Ordinal < 1 || r.Position.Ordinal > 4) && r.Position.Ordinal != -1) {
		return fmt.Errorf("%w: invalid weekday position", domain.ErrInvalid)
	}

	return nil
}

func (r Rule) validateFrequency() error {
	switch r.Frequency {
	case Custom:
		if len(r.CalendarDates) == 0 || len(r.Weekdays) != 0 || r.DayOfMonth != 0 ||
			r.Position != nil || r.Month != 0 {
			return fmt.Errorf("%w: custom recurrence requires explicit dates only", domain.ErrInvalid)
		}

		for i, date := range r.CalendarDates {
			if date.IsZero() || i > 0 && !date.After(r.CalendarDates[i-1]) {
				return fmt.Errorf("%w: custom dates must be ordered and unique", domain.ErrInvalid)
			}
		}
	case Daily:
		if len(r.CalendarDates) != 0 || len(r.Weekdays) != 0 || r.DayOfMonth != 0 || r.Position != nil || r.Month != 0 {
			return fmt.Errorf("%w: daily rule has calendar selectors", domain.ErrInvalid)
		}
	case Weekly:
		if len(r.CalendarDates) != 0 || len(r.Weekdays) == 0 || r.DayOfMonth != 0 || r.Position != nil || r.Month != 0 {
			return fmt.Errorf("%w: weekly rule requires weekdays only", domain.ErrInvalid)
		}

		if err := validateWeekdays(r.Weekdays); err != nil {
			return err
		}
	case Monthly:
		if len(r.CalendarDates) != 0 || (r.DayOfMonth < 1 || r.DayOfMonth > 31) == (r.Position == nil) || r.Month != 0 {
			return fmt.Errorf("%w: monthly rule requires a day or position", domain.ErrInvalid)
		}
	case Yearly:
		if len(r.CalendarDates) != 0 || r.Month < time.January || r.Month > time.December ||
			((r.DayOfMonth < 1 || r.DayOfMonth > 31) == (r.Position == nil)) {
			return fmt.Errorf("%w: yearly rule requires month and day or position", domain.ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: unsupported recurrence frequency", domain.ErrInvalid)
	}

	return nil
}

func validateWeekdays(weekdays []time.Weekday) error {
	seen := map[time.Weekday]bool{}
	for _, day := range weekdays {
		if day < time.Sunday || day > time.Saturday || seen[day] {
			return fmt.Errorf("%w: invalid or duplicate weekday", domain.ErrInvalid)
		}

		seen[day] = true
	}

	return nil
}

// OccurrenceStart returns the first matching UTC occurrence at or after from.
// Day-of-month rules clamp to the last day of short months.
func (r Rule) OccurrenceStart(from time.Time) (time.Time, bool) {
	if r.Validate() != nil || r.Paused || r.ArchivedAt != nil {
		return time.Time{}, false
	}

	if r.Frequency == Custom {
		for _, at := range r.CalendarDates {
			at = at.UTC()
			if !at.Before(from.UTC()) && !at.Before(r.StartAt.UTC()) &&
				(r.EndAt == nil || !at.After(r.EndAt.UTC())) {
				return at, true
			}
		}

		return time.Time{}, false
	}

	location, err := time.LoadLocation(r.Timezone)
	if err != nil {
		return time.Time{}, false
	}

	from = from.UTC()

	from = from.In(location)

	start := r.StartAt.In(location)
	if from.Before(start) {
		from = start
	}

	for i := range 366 * 100 {
		// Advance the civil date in UTC: AddDate on a local midnight can
		// normalize into the next day when that midnight is skipped by DST.
		date := time.Date(from.Year(), from.Month(), from.Day()+i, 0, 0, 0, 0, time.UTC)

		candidate := time.Date(date.Year(), date.Month(), date.Day(),
			start.Hour(), start.Minute(), start.Second(), start.Nanosecond(), location)
		if candidate.Before(from) {
			continue
		}

		if r.EndAt != nil && candidate.After(r.EndAt.In(location)) {
			return time.Time{}, false
		}

		if matches(r, candidate) {
			return candidate.UTC(), true
		}
	}

	return time.Time{}, false
}

func matches(r Rule, d time.Time) bool {
	base := r.StartAt.In(d.Location())
	switch r.Frequency {
	case Daily:
		days := civilDays(d) - civilDays(base)

		return days >= 0 && days%r.Interval == 0
	case Weekly:
		weekStart := func(t time.Time) time.Time {
			return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
		}

		weeks := (civilDays(weekStart(d)) - civilDays(weekStart(base))) / 7
		if weeks < 0 || weeks%r.Interval != 0 {
			return false
		}

		for _, day := range r.Weekdays {
			if day == d.Weekday() {
				return true
			}
		}
	case Monthly:
		months := (d.Year()-base.Year())*12 + int(d.Month()-base.Month())

		return months >= 0 && months%r.Interval == 0 && selectorDay(d, r.DayOfMonth, r.Position)
	case Yearly:
		return d.Year() >= base.Year() && (d.Year()-base.Year())%r.Interval == 0 &&
			d.Month() == r.Month && selectorDay(d, r.DayOfMonth, r.Position)
	}

	return false
}

func civilDays(value time.Time) int {
	utcDate := time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)

	return int(utcDate.Unix() / 86400)
}

func selectorDay(d time.Time, day int, p *Position) bool {
	if p == nil {
		last := time.Date(d.Year(), d.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		if day > last {
			day = last
		}

		return d.Day() == day
	}

	if d.Weekday() != p.Weekday {
		return false
	}

	if p.Ordinal == -1 {
		return d.AddDate(0, 0, 7).Month() != d.Month()
	}

	return (d.Day()-1)/7+1 == p.Ordinal
}

type Occurrence struct {
	RuleID    string
	StartAt   time.Time
	Target    Target
	TargetID  string
	CreatedAt time.Time
}

func (o Occurrence) Validate() error {
	if o.RuleID == "" || o.TargetID == "" || o.StartAt.IsZero() ||
		(o.Target != Task && o.Target != Invoice) {
		return fmt.Errorf("%w: invalid occurrence", domain.ErrInvalid)
	}

	return nil
}

// RuleRepository implementations must enforce optimistic version updates.
type RuleRepository interface {
	Create(context.Context, Rule) error
	Get(context.Context, string) (Rule, error)
	ListActive(context.Context) ([]Rule, error)
	// ListByTarget returns every rule of an owner's target, archived ones included.
	ListByTarget(ctx context.Context, ownerID string, target Target, targetID string) ([]Rule, error)
	Update(context.Context, Rule) error
}

// RuleIdempotencyRepository resolves a concurrent create that already won with
// the same owner-scoped request identity.
type RuleIdempotencyRepository interface {
	GetByIdempotencyKey(
		context.Context,
		string,
		Target,
		string,
		string,
	) (Rule, error)
}

// OccurrenceRepository must enforce a unique key on (ruleId, occurrenceStart).
// CreateIfAbsent returns created=false for retries of the same occurrence.
type OccurrenceRepository interface {
	CreateIfAbsent(context.Context, Occurrence) (created bool, err error)
	CountByRule(context.Context, string) (int, error)
	LastByRule(context.Context, string) (time.Time, bool, error)
	Get(context.Context, string, time.Time) (Occurrence, bool, error)
}

// Service coordinates rule lifecycle and idempotent occurrence persistence.
type Service struct {
	rules       RuleRepository
	occurrences OccurrenceRepository
	clock       domain.Clock
}

func NewService(rules RuleRepository, occurrences OccurrenceRepository, clock domain.Clock) *Service {
	return &Service{rules: rules, occurrences: occurrences, clock: clock}
}

func (s *Service) Save(ctx context.Context, rule Rule) (Rule, error) {
	now := s.clock.Now().UTC()
	if rule.Version == 0 {
		return s.createRule(ctx, rule, now)
	}

	current, err := s.rules.Get(ctx, rule.ID)
	if err != nil {
		return Rule{}, err
	}

	if current.OwnerID != rule.OwnerID || current.WorkspaceID != rule.WorkspaceID ||
		current.Target != rule.Target || current.TargetID != rule.TargetID {
		return Rule{}, domain.ErrInvalid
	}

	if current.Version != rule.Version {
		return Rule{}, domain.ErrConflict
	}

	if current.ArchivedAt != nil {
		return Rule{}, domain.ErrArchived
	}

	if rule.IdempotencyKey == "" {
		rule.IdempotencyKey = current.IdempotencyKey
	} else if rule.IdempotencyKey != current.IdempotencyKey {
		return Rule{}, domain.ErrInvalid
	}

	rule.Version++
	rule.CreatedAt = current.CreatedAt
	rule.ArchivedAt = current.ArchivedAt
	rule.UpdatedAt = now

	rule.StartAt = rule.StartAt.UTC()
	if rule.EndAt != nil {
		v := rule.EndAt.UTC()
		rule.EndAt = &v
	}

	if err := rule.Validate(); err != nil {
		return Rule{}, err
	}

	return rule, s.rules.Update(ctx, rule)
}

func (s *Service) createRule(ctx context.Context, rule Rule, now time.Time) (Rule, error) {
	rule.Version, rule.CreatedAt = 1, now

	rule.StartAt = rule.StartAt.UTC()
	if rule.EndAt != nil {
		end := rule.EndAt.UTC()
		rule.EndAt = &end
	}

	rule.UpdatedAt = now
	if err := rule.Validate(); err != nil {
		return Rule{}, err
	}

	if err := s.rules.Create(ctx, rule); err != nil {
		return s.replayCreateConflict(ctx, rule, err)
	}

	return rule, nil
}

func (s *Service) replayCreateConflict(ctx context.Context, rule Rule, createErr error) (Rule, error) {
	if !errors.Is(createErr, domain.ErrConflict) || rule.IdempotencyKey == "" {
		return Rule{}, createErr
	}

	repository, ok := s.rules.(RuleIdempotencyRepository)
	if !ok {
		return Rule{}, createErr
	}

	existing, err := repository.GetByIdempotencyKey(
		ctx,
		rule.OwnerID,
		rule.Target,
		rule.TargetID,
		rule.IdempotencyKey,
	)
	if errors.Is(err, domain.ErrNotFound) {
		return Rule{}, createErr
	}

	if err != nil {
		return Rule{}, err
	}

	return existing, nil
}

func (s *Service) SetPaused(ctx context.Context, id string, version uint64, paused bool) (Rule, error) {
	rule, err := s.rules.Get(ctx, id)
	if err != nil {
		return Rule{}, err
	}

	if rule.Version != version {
		return Rule{}, domain.ErrConflict
	}

	if rule.ArchivedAt != nil {
		return Rule{}, domain.ErrArchived
	}

	rule.Paused = paused
	rule.Version++
	rule.UpdatedAt = s.clock.Now().UTC()

	return rule, s.rules.Update(ctx, rule)
}

func (s *Service) Archive(ctx context.Context, id string, version uint64) (Rule, error) {
	rule, err := s.rules.Get(ctx, id)
	if err != nil {
		return Rule{}, err
	}

	if rule.Version != version {
		return Rule{}, domain.ErrConflict
	}

	if rule.ArchivedAt != nil {
		return Rule{}, domain.ErrArchived
	}

	now := s.clock.Now().UTC()
	rule.ArchivedAt = &now
	rule.Version++
	rule.UpdatedAt = now

	return rule, s.rules.Update(ctx, rule)
}

func (s *Service) Restore(ctx context.Context, id string, version uint64) (Rule, error) {
	rule, err := s.rules.Get(ctx, id)
	if err != nil {
		return Rule{}, err
	}

	if rule.Version != version {
		return Rule{}, domain.ErrConflict
	}

	if rule.ArchivedAt == nil {
		return Rule{}, domain.ErrInvalid
	}

	rule.ArchivedAt = nil
	rule.Version++

	rule.UpdatedAt = s.clock.Now().UTC()
	if err := rule.Validate(); err != nil {
		return Rule{}, err
	}

	return rule, s.rules.Update(ctx, rule)
}

// GenerateOwned prevents an authenticated caller from creating occurrences for
// another owner's rule. Internal scheduled work uses Generate directly.
func (s *Service) GenerateOwned(ctx context.Context, ownerID, id string, from time.Time) (Occurrence, bool, error) {
	rule, err := s.rules.Get(ctx, id)
	if err != nil {
		return Occurrence{}, false, err
	}

	if rule.OwnerID != ownerID {
		return Occurrence{}, false, domain.ErrNotFound
	}

	return s.Generate(ctx, id, from)
}

func (s *Service) Generate(ctx context.Context, id string, from time.Time) (Occurrence, bool, error) {
	rule, err := s.rules.Get(ctx, id)
	if err != nil {
		return Occurrence{}, false, err
	}

	at, ok := rule.OccurrenceStart(from)
	if !ok {
		return Occurrence{}, false, nil
	}
	// Replays must work even when the rule has reached its maximum count.
	if existing, found, err := s.occurrences.Get(ctx, id, at); err != nil || found {
		return existing, false, err
	}

	if rule.MaxCount > 0 {
		count, countErr := s.occurrences.CountByRule(ctx, id)
		if countErr != nil {
			return Occurrence{}, false, countErr
		}

		if count >= rule.MaxCount {
			return Occurrence{}, false, nil
		}
	}

	o := Occurrence{
		RuleID: rule.ID, StartAt: at.UTC(), Target: rule.Target,
		TargetID: rule.TargetID, CreatedAt: s.clock.Now().UTC(),
	}
	created, err := s.occurrences.CreateIfAbsent(ctx, o)

	return o, created, err
}

// GenerateForStatus records one status-triggered occurrence. The transition
// time is its stable identity, so retries cannot produce duplicate tasks.
func (s *Service) GenerateForStatus(
	ctx context.Context,
	ownerID, id string,
	occurredAt time.Time,
) (Occurrence, bool, error) {
	rule, err := s.rules.Get(ctx, id)
	if err != nil {
		return Occurrence{}, false, err
	}

	if rule.OwnerID != ownerID {
		return Occurrence{}, false, domain.ErrNotFound
	}

	if rule.Paused || rule.ArchivedAt != nil || rule.TriggerStatus == "" ||
		rule.Target != Task || rule.Strategy != NewTask || occurredAt.IsZero() {
		return Occurrence{}, false, domain.ErrInvalid
	}

	if existing, found, getErr := s.occurrences.Get(ctx, id, occurredAt.UTC()); getErr != nil || found {
		return existing, false, getErr
	}

	if rule.MaxCount > 0 {
		count, countErr := s.occurrences.CountByRule(ctx, id)
		if countErr != nil {
			return Occurrence{}, false, countErr
		}

		if count >= rule.MaxCount {
			return Occurrence{}, false, nil
		}
	}

	occurrence := Occurrence{
		RuleID: id, StartAt: occurredAt.UTC(), Target: rule.Target,
		TargetID: rule.TargetID, CreatedAt: s.clock.Now().UTC(),
	}
	created, err := s.occurrences.CreateIfAbsent(ctx, occurrence)

	return occurrence, created, err
}

func (s *Service) processDueRule(
	ctx context.Context,
	rule Rule,
	now time.Time,
	notify func(context.Context, Rule, Occurrence) error,
) error {
	last, exists, err := s.occurrences.LastByRule(ctx, rule.ID)
	if err != nil {
		return err
	}

	from := rule.StartAt
	if exists {
		previous, found, err := s.occurrences.Get(ctx, rule.ID, last)
		if err != nil {
			return err
		}

		if found {
			// A persisted occurrence may not have reached the Inbox after a
			// crash or transient notification failure. Notification itself is
			// idempotent, so replaying the cursor is safe.
			if err := notify(ctx, rule, previous); err != nil {
				return err
			}
		}

		from = last.Add(time.Nanosecond)
	}

	if rule.MaxCount > 0 {
		count, err := s.occurrences.CountByRule(ctx, rule.ID)
		if err != nil {
			return err
		}

		if count >= rule.MaxCount {
			return nil
		}
	}

	for {
		at, ok := rule.OccurrenceStart(from)
		if !ok || at.After(now) {
			return nil
		}

		occurrence, _, err := s.Generate(ctx, rule.ID, at)
		if err != nil {
			return err
		}

		if occurrence.RuleID == "" {
			// Another worker may have consumed the last allowed occurrence.
			return nil
		}

		if err := notify(ctx, rule, occurrence); err != nil {
			return err
		}

		from = at.Add(time.Nanosecond)
	}
}

// ProcessDue evaluates enabled rules in the server and emits each due occurrence
// through notify. The persisted occurrence cursor makes retries advance safely.
func (s *Service) ProcessDue(
	ctx context.Context,
	notify func(context.Context, Rule, Occurrence) error,
) error {
	if notify == nil {
		return fmt.Errorf("%w: recurrence notifier is required", domain.ErrInvalid)
	}

	rules, err := s.rules.ListActive(ctx)
	if err != nil {
		return err
	}

	now := s.clock.Now().UTC()

	for _, rule := range rules {
		if rule.TriggerStatus != "" {
			continue
		}

		if err := s.processDueRule(ctx, rule, now, notify); err != nil {
			return err
		}
	}

	return nil
}

// MaxPreview bounds how many upcoming occurrences a preview returns.
const MaxPreview = 24

// previewSteps bounds the search for occurrences of a rule that rarely matches.
const previewSteps = 5000

// Preview lists the next occurrences of a rule at or after from, honouring its end date and
// occurrence count, without persisting anything. A paused rule is previewed as if it ran, so an
// editor can show the effect of a draft. The rule is validated, never trusted.
func Preview(rule Rule, from time.Time, count int) ([]time.Time, error) {
	if rule.ID == "" {
		rule.ID = "preview"
	}

	if rule.Version == 0 {
		rule.Version = 1
	}

	rule.Paused, rule.ArchivedAt = false, nil
	if err := rule.Validate(); err != nil {
		return nil, err
	}

	if count < 1 {
		count = 5
	}

	count = min(count, MaxPreview)
	from = from.UTC()

	var out []time.Time

	cursor, index := rule.StartAt.UTC(), 0
	for range previewSteps {
		at, ok := rule.OccurrenceStart(cursor)
		if !ok {
			break
		}

		index++
		if rule.MaxCount > 0 && index > rule.MaxCount {
			break
		}

		if !at.Before(from) {
			out = append(out, at)
			if len(out) == count {
				break
			}
		}

		cursor = at.Add(time.Second)
	}

	return out, nil
}

// GetOwned returns a rule only to its owner: another owner's rule does not exist.
func (s *Service) GetOwned(ctx context.Context, ownerID, id string) (Rule, error) {
	rule, err := s.rules.Get(ctx, id)
	if err != nil {
		return Rule{}, err
	}

	if rule.OwnerID != ownerID {
		return Rule{}, domain.ErrNotFound
	}

	return rule, nil
}

// RebindTarget moves a task rule to the item representing its next
// occurrence. The rule identity and occurrence cursor stay stable, so the
// operation does not reset maxCount or make a second recurrence stream.
func (s *Service) RebindTarget(
	ctx context.Context,
	ownerID, id string,
	version uint64,
	targetID string,
) (Rule, error) {
	if targetID == "" {
		return Rule{}, fmt.Errorf("%w: recurrence target is required", domain.ErrInvalid)
	}

	rule, err := s.GetOwned(ctx, ownerID, id)
	if err != nil {
		return Rule{}, err
	}

	if rule.Version != version {
		return Rule{}, domain.ErrConflict
	}

	if rule.ArchivedAt != nil {
		return Rule{}, domain.ErrArchived
	}

	if rule.Target != Task {
		return Rule{}, fmt.Errorf("%w: only task recurrences can move targets", domain.ErrInvalid)
	}

	rule.TargetID = targetID
	rule.Version++

	rule.UpdatedAt = s.clock.Now().UTC()
	if err := rule.Validate(); err != nil {
		return Rule{}, err
	}

	return rule, s.rules.Update(ctx, rule)
}

// ListOwned returns the rules of an owner's target; archived ones only when asked for.
func (s *Service) ListOwned(
	ctx context.Context,
	ownerID string,
	target Target,
	targetID string,
	archived *bool,
) ([]Rule, error) {
	rules, err := s.rules.ListByTarget(ctx, ownerID, target, targetID)
	if err != nil {
		return nil, err
	}

	out := make([]Rule, 0, len(rules))
	for _, rule := range rules {
		if archived == nil || (rule.ArchivedAt != nil) == *archived {
			out = append(out, rule)
		}
	}

	return out, nil
}
