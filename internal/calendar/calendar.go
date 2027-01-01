// Package calendar publishes the Girdra deadlines as one private iCalendar
// (RFC 5545) subscription feed per user.
//
// The feed is a projection: it reads the items of the lists the user chose and
// never copies them. Its only persisted state is the configuration (chosen
// lists, reminders) and the SHA-256 hash of the secret token that authorizes
// the public, unauthenticated subscription URL. The clear token is returned
// once, when it is (re)generated; regenerating or revoking it invalidates the
// previous URL at once.
package calendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/productivity"
)

// MaxLists bounds the lists of one feed, so one subscription poll stays cheap.
const MaxLists = 100

const (
	tokenPrefix     = "hcal_"
	tokenRandomSize = 32
	maxListIDLength = 200
)

var tokenPattern = regexp.MustCompile(`^hcal_[A-Za-z0-9_-]{43}$`)

// AllDayReminder is the alarm of a date-only deadline, relative to the start
// of its day in the subscriber's own time zone.
type AllDayReminder string

const (
	AllDayReminderNone       AllDayReminder = "none"
	AllDayReminderSameDay    AllDayReminder = "same-day-9h"
	AllDayReminderDayBefore  AllDayReminder = "day-before-9h"
	AllDayReminderWeekBefore AllDayReminder = "week-before-9h"
)

// TimedReminder is the alarm of a deadline that carries a time of day.
type TimedReminder string

const (
	TimedReminderNone      TimedReminder = "none"
	TimedReminderAtTime    TimedReminder = "at-time"
	TimedReminder15Minutes TimedReminder = "15m"
	TimedReminder30Minutes TimedReminder = "30m"
	TimedReminder1Hour     TimedReminder = "1h"
	TimedReminder1Day      TimedReminder = "1d"
)

var (
	allDayReminders = []AllDayReminder{
		AllDayReminderNone, AllDayReminderSameDay, AllDayReminderDayBefore, AllDayReminderWeekBefore,
	}
	timedReminders = []TimedReminder{
		TimedReminderNone, TimedReminderAtTime, TimedReminder15Minutes,
		TimedReminder30Minutes, TimedReminder1Hour, TimedReminder1Day,
	}
)

// Feed is the calendar configuration of one user.
type Feed struct {
	UserID         string
	Version        int64
	ListIDs        []string
	AllDayReminder AllDayReminder
	TimedReminder  TimedReminder
	// TokenHash is the hex SHA-256 of the active token; empty when no URL is
	// published (never generated or revoked).
	TokenHash string
	// TokenHint is the last characters of the token, shown to recognize it.
	TokenHint      string
	TokenCreatedAt *time.Time
}

// Active reports whether a subscription URL is currently published.
func (f Feed) Active() bool { return f.TokenHash != "" }

// DefaultFeed is the state of a user who never configured the calendar:
// no list and no URL, with the usual reminders of calendar apps.
func DefaultFeed(userID string) Feed {
	return Feed{
		UserID: normalizeUser(userID), Version: 1, ListIDs: []string{},
		AllDayReminder: AllDayReminderDayBefore, TimedReminder: TimedReminder30Minutes,
	}
}

type Repository interface {
	// GetFeed returns the feed of the user, creating the default one on first read.
	GetFeed(ctx context.Context, userID string) (Feed, error)
	UpdateFeed(ctx context.Context, value Feed, expectedVersion int64) (Feed, error)
	// FindFeedByTokenHash returns domain.ErrNotFound when no feed publishes this token.
	FindFeedByTokenHash(ctx context.Context, tokenHash string) (Feed, error)
}

// Organization reads the lists and items the feed projects.
type Organization interface {
	GetList(ctx context.Context, owner, id string) (productivity.OrganizationList, error)
	ListItems(
		ctx context.Context,
		owner, listID string,
		f productivity.OrganizationFilter,
	) ([]productivity.Item, error)
}

type Service struct {
	repository   Repository
	organization Organization
	clock        domain.Clock
}

func NewService(repository Repository, organization *productivity.OrganizationService) *Service {
	return NewServiceWith(repository, organization, domain.UTCClock{})
}

// NewServiceWith lets tests inject the organization reader and the clock.
func NewServiceWith(repository Repository, organization Organization, clock domain.Clock) *Service {
	return &Service{repository: repository, organization: organization, clock: clock}
}

func normalizeUser(userID string) string {
	return strings.ToLower(strings.TrimSpace(userID))
}

func (s *Service) GetFeed(ctx context.Context, userID string) (Feed, error) {
	userID = normalizeUser(userID)
	if userID == "" {
		return Feed{}, fmt.Errorf("%w: user is required", domain.ErrInvalid)
	}

	return s.repository.GetFeed(ctx, userID)
}

// Settings are the user-editable part of a feed.
type Settings struct {
	ListIDs        []string
	AllDayReminder AllDayReminder
	TimedReminder  TimedReminder
}

// Configure replaces the chosen lists and reminders; the token is unchanged.
// Each list must be an active list of the user.
func (s *Service) Configure(
	ctx context.Context,
	userID string,
	value Settings,
	expectedVersion int64,
) (Feed, error) {
	current, err := s.current(ctx, userID, expectedVersion)
	if err != nil {
		return Feed{}, err
	}

	if !slices.Contains(allDayReminders, value.AllDayReminder) ||
		!slices.Contains(timedReminders, value.TimedReminder) {
		return Feed{}, fmt.Errorf("%w: invalid calendar reminder", domain.ErrInvalid)
	}

	listIDs, err := s.normalizeLists(ctx, current.UserID, value.ListIDs)
	if err != nil {
		return Feed{}, err
	}

	current.ListIDs = listIDs
	current.AllDayReminder = value.AllDayReminder
	current.TimedReminder = value.TimedReminder

	return s.repository.UpdateFeed(ctx, current, expectedVersion)
}

func (s *Service) normalizeLists(ctx context.Context, owner string, raw []string) ([]string, error) {
	if len(raw) > MaxLists {
		return nil, message.CalendarListsLimit.As(domain.ErrInvalid, "max", MaxLists)
	}

	listIDs := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))

	for _, value := range raw {
		id := strings.TrimSpace(value)
		if id == "" || len(id) > maxListIDLength || seen[id] {
			return nil, fmt.Errorf("%w: invalid calendar list %q", domain.ErrInvalid, value)
		}

		list, err := s.organization.GetList(ctx, owner, id)
		if errors.Is(err, domain.ErrNotFound) || err == nil && list.IsArchived() {
			return nil, fmt.Errorf("%w: unknown calendar list %q", domain.ErrInvalid, value)
		}

		if err != nil {
			return nil, err
		}

		seen[id] = true
		listIDs = append(listIDs, id)
	}

	return listIDs, nil
}

// RotateToken publishes a new subscription URL and invalidates the previous
// one. The clear token is only returned here.
func (s *Service) RotateToken(ctx context.Context, userID string, expectedVersion int64) (Feed, string, error) {
	current, err := s.current(ctx, userID, expectedVersion)
	if err != nil {
		return Feed{}, "", err
	}

	random := make([]byte, tokenRandomSize)
	if _, err = rand.Read(random); err != nil {
		return Feed{}, "", fmt.Errorf("calendar token: %w", err)
	}

	token := tokenPrefix + base64.RawURLEncoding.EncodeToString(random)
	now := s.clock.Now().UTC()
	current.TokenHash = HashToken(token)
	current.TokenHint = token[len(token)-4:]
	current.TokenCreatedAt = &now

	updated, err := s.repository.UpdateFeed(ctx, current, expectedVersion)
	if err != nil {
		return Feed{}, "", err
	}

	return updated, token, nil
}

// RevokeToken unpublishes the subscription URL; the configuration is kept.
func (s *Service) RevokeToken(ctx context.Context, userID string, expectedVersion int64) (Feed, error) {
	current, err := s.current(ctx, userID, expectedVersion)
	if err != nil {
		return Feed{}, err
	}

	current.TokenHash = ""
	current.TokenHint = ""
	current.TokenCreatedAt = nil

	return s.repository.UpdateFeed(ctx, current, expectedVersion)
}

func (s *Service) current(ctx context.Context, userID string, expectedVersion int64) (Feed, error) {
	if expectedVersion < 1 {
		return Feed{}, fmt.Errorf("%w: invalid calendar version", domain.ErrInvalid)
	}

	current, err := s.GetFeed(ctx, userID)
	if err != nil {
		return Feed{}, err
	}

	if current.Version != expectedVersion {
		return Feed{}, domain.ErrConflict
	}

	return current, nil
}

// HashToken is the stored, non-reversible form of a token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

// FeedForToken resolves the feed a public request may read. Any malformed,
// unknown or revoked token yields domain.ErrNotFound, without distinction.
func (s *Service) FeedForToken(ctx context.Context, token string) (Feed, error) {
	if !tokenPattern.MatchString(token) {
		return Feed{}, domain.ErrNotFound
	}

	feed, err := s.repository.FindFeedByTokenHash(ctx, HashToken(token))
	if err != nil {
		return Feed{}, err
	}

	if !feed.Active() {
		return Feed{}, domain.ErrNotFound
	}

	return feed, nil
}

// Event is one deadline of the feed.
type Event struct {
	UID          string
	Title        string
	ListName     string
	PublicID     string
	Due          time.Time
	AllDay       bool
	LastModified time.Time
	Sequence     uint64
}

// Events reads the open deadlines of the chosen lists. A list that was
// archived or removed since it was chosen is skipped. Closed items (done or
// closed status group, completion date, archived item or source) are left out.
func (s *Service) Events(ctx context.Context, feed Feed) ([]Event, error) {
	events := []Event{}

	for _, listID := range feed.ListIDs {
		list, err := s.organization.GetList(ctx, feed.UserID, listID)
		if errors.Is(err, domain.ErrNotFound) || err == nil && list.IsArchived() {
			continue
		}

		if err != nil {
			return nil, err
		}

		archived := false

		items, err := s.organization.ListItems(
			ctx, feed.UserID, listID, productivity.OrganizationFilter{Archived: &archived},
		)
		if err != nil {
			return nil, err
		}

		groups := statusGroups(list)
		for _, item := range items {
			if event, ok := eventFor(item, list.Name, groups); ok {
				events = append(events, event)
			}
		}
	}

	slices.SortStableFunc(events, func(a, b Event) int {
		if c := a.Due.Compare(b.Due); c != 0 {
			return c
		}

		return strings.Compare(a.UID, b.UID)
	})

	return events, nil
}

func statusGroups(list productivity.OrganizationList) map[string]productivity.StatusGroup {
	groups := map[string]productivity.StatusGroup{}

	add := func(statuses []productivity.ListStatus) {
		for _, status := range statuses {
			key := strings.ToLower(strings.TrimSpace(status.Name))
			if _, exists := groups[key]; !exists {
				groups[key] = status.Group
			}
		}
	}

	add(list.EffectiveStatuses())

	for _, set := range list.StatusSets {
		add(set.Statuses)
	}

	return groups
}

func isFinalItemStatus(groups map[string]productivity.StatusGroup, name string) bool {
	if group, defined := groups[strings.ToLower(strings.TrimSpace(name))]; defined {
		return group.IsFinal()
	}

	return productivity.IsFinalStatus(nil, name)
}

func eventFor(
	item productivity.Item,
	listName string,
	groups map[string]productivity.StatusGroup,
) (Event, bool) {
	if item.IsArchived() || item.CompletedAt != nil ||
		isFinalItemStatus(groups, item.Status) {
		return Event{}, false
	}

	due := item.DueAt
	title := item.Title

	if source := item.Source; source != nil {
		if source.Archived || source.CompletedAt != nil || source.StatusGroup.IsFinal() {
			return Event{}, false
		}

		if source.Date != nil {
			due = source.Date
		}

		if strings.TrimSpace(title) == "" {
			title = source.Title
		}
	}

	if due == nil || due.IsZero() {
		return Event{}, false
	}

	value := due.UTC()
	title = strings.TrimSpace(title)

	if title == "" {
		title = "Untitled"
	}

	return Event{
		UID: item.ID, Title: title, ListName: listName, PublicID: item.PublicID,
		Due: value, AllDay: isDateOnly(value), LastModified: item.UpdatedAt.UTC(), Sequence: item.Version,
	}, true
}

// isDateOnly follows the Girdra convention for deadlines: an instant at UTC
// midnight is a date without time of day.
func isDateOnly(value time.Time) bool {
	return value.Hour() == 0 && value.Minute() == 0 && value.Second() == 0 && value.Nanosecond() == 0
}
