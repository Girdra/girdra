package notification

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

type Severity string

const (
	SeverityInfo    Severity = "info"
	SeveritySuccess Severity = "success"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

type Notification struct {
	ID            string
	UserID        string
	Type          string
	Severity      Severity
	Title         string
	Body          string
	Route         string
	Payload       map[string]string
	SourceEventID string
	CreatedAt     time.Time
	ReadAt        *time.Time
	ArchivedAt    *time.Time
	SnoozedUntil  *time.Time
	Priority      string
	WorkspaceID   string
	ItemID        string
	Context       map[string]string
	Category      string
	// Code names the text of the notification, with its variables in Params. It
	// is empty when a person wrote the title and the body.
	Code   string
	Params map[string]string
}

func (n Notification) Validate() error {
	if strings.TrimSpace(n.ID) == "" || strings.TrimSpace(n.UserID) == "" ||
		strings.TrimSpace(n.Type) == "" {
		return fmt.Errorf(
			"%w: notification identity is required",
			domain.ErrInvalid,
		)
	}

	if strings.TrimSpace(n.Title) == "" || strings.TrimSpace(n.Body) == "" {
		return fmt.Errorf(
			"%w: notification title and body are required",
			domain.ErrInvalid,
		)
	}

	if n.Severity != SeverityInfo && n.Severity != SeveritySuccess &&
		n.Severity != SeverityWarning &&
		n.Severity != SeverityError {
		return fmt.Errorf(
			"%w: invalid notification severity",
			domain.ErrInvalid,
		)
	}

	if n.Route != "" {
		// An internal path starts with a single slash. Anything else is refused, whatever its scheme
		// (https:, javascript:, data:, …), which a list of schemes could not cover.
		u, err := url.Parse(n.Route)
		if err != nil || !strings.HasPrefix(n.Route, "/") || u.IsAbs() || u.Host != "" ||
			strings.HasPrefix(n.Route, "//") || strings.HasPrefix(n.Route, `/\`) ||
			strings.ContainsAny(n.Route, "\x00\r\n") {
			return fmt.Errorf(
				"%w: notification route must be an internal path",
				domain.ErrInvalid,
			)
		}
	}

	return nil
}

type Filter struct {
	IncludeArchived bool
	ArchivedOnly    bool
	UnreadOnly      bool
	Category        string
	WorkspaceID     string
	Now             time.Time
}

// UserPreferences stores presentation choices independently for each owner and
// workspace. Version advances atomically on every update.
type UserPreferences struct {
	UserID        string
	WorkspaceID   string
	Version       int64
	PrimaryEvents []string
	Sort          string
	GroupBy       string
	ShowAll       bool
	OpenMode      string
}

type Repository interface {
	Create(context.Context, Notification) error
	CreateIfAbsent(context.Context, Notification) (bool, error)
	List(context.Context, string, Filter) ([]Notification, error)
	MarkRead(context.Context, string, string, time.Time) error
	MarkAllRead(context.Context, string, time.Time) error
	Archive(context.Context, string, string, time.Time) error
	Restore(context.Context, string, string) error
	Snooze(context.Context, string, string, time.Time) error
	SetRead(context.Context, string, string, bool, time.Time) error
	GetPreferences(context.Context, string, string) (UserPreferences, error)
	UpdatePreferences(context.Context, UserPreferences, int64) (UserPreferences, error)
}

// RecurrenceOccurrence is the stable event contract consumed from a recurrence
// producer. The recurrence rule itself intentionally lives elsewhere.
type RecurrenceOccurrence struct {
	RuleID       string
	OccurrenceAt time.Time
	DueAt        time.Time
	SnoozedUntil *time.Time
	UserID       string
	WorkspaceID  string
	ItemID       string
	Context      map[string]string
	Title        string
	Body         string
	Route        string
}

// InboxEvent identifies a source activity without copying its business data.
type InboxEvent struct {
	SourceEventID, UserID, Type, WorkspaceID, ItemID string
	Context                                          map[string]string
	Title, Body, Route                               string
	// Code and Params give the title and the body: see Notification.
	Code      string
	Params    map[string]string
	CreatedAt time.Time
}

type PushSender interface {
	Send(context.Context, string, string, string, string, string) error
}

const (
	inboxCategoryPrimary = "primary"
	inboxCategoryOther   = "other"
)

var inboxEventCategories = map[string]string{
	"mention": inboxCategoryPrimary, "comment": inboxCategoryPrimary, "comment.reply": inboxCategoryPrimary,
	"comment.assigned": inboxCategoryPrimary, "task.assigned": inboxCategoryPrimary, "share": inboxCategoryPrimary,
	"reaction": inboxCategoryPrimary, "reminder.due": inboxCategoryPrimary, "recurrence.due": inboxCategoryPrimary,
	"item.created": inboxCategoryOther, "status.changed": inboxCategoryOther,
	"assignee.changed": inboxCategoryOther, "title.changed": inboxCategoryOther, "field.changed": inboxCategoryOther,
	"subtask.created": inboxCategoryOther, "follower.added": inboxCategoryOther,
	"dependency.resolved": inboxCategoryPrimary, "portal.request": inboxCategoryPrimary,
}

const maxPushAttempts = 3

type Service struct {
	repository Repository
	clock      domain.Clock
	pusher     PushSender
}

func NewService(
	repository Repository,
	clock domain.Clock,
) *Service {
	return &Service{repository: repository, clock: clock}
}

func NewServiceWithPush(
	repository Repository,
	clock domain.Clock,
	pusher PushSender,
) *Service {
	return &Service{
		repository: repository,
		clock:      clock,
		pusher:     pusher,
	}
}

func (s *Service) List(
	ctx context.Context,
	userID string,
	filter Filter,
) ([]Notification, error) {
	filter.Now = s.clock.Now().UTC()

	return s.repository.List(
		ctx,
		strings.ToLower(strings.TrimSpace(userID)),
		filter,
	)
}

func DefaultPreferences(userID, workspaceID string) UserPreferences {
	return UserPreferences{
		UserID: strings.ToLower(strings.TrimSpace(userID)), WorkspaceID: strings.TrimSpace(workspaceID),
		Version: 1, PrimaryEvents: []string{}, Sort: "newest", GroupBy: "date", OpenMode: "panel",
	}
}

func (s *Service) GetPreferences(ctx context.Context, userID, workspaceID string) (UserPreferences, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return UserPreferences{}, fmt.Errorf("%w: workspace is required", domain.ErrInvalid)
	}

	return s.repository.GetPreferences(ctx, strings.ToLower(strings.TrimSpace(userID)), strings.TrimSpace(workspaceID))
}

func (s *Service) UpdatePreferences(
	ctx context.Context,
	value UserPreferences,
	expectedVersion int64,
) (UserPreferences, error) {
	value.UserID = strings.ToLower(strings.TrimSpace(value.UserID))
	value.WorkspaceID = strings.TrimSpace(value.WorkspaceID)
	value.Sort = strings.TrimSpace(value.Sort)
	value.GroupBy = strings.TrimSpace(value.GroupBy)

	value.OpenMode = strings.TrimSpace(value.OpenMode)
	if value.UserID == "" || value.WorkspaceID == "" || expectedVersion < 1 ||
		(value.Sort != "newest" && value.Sort != "oldest") ||
		(value.GroupBy != "date" && value.GroupBy != "context") ||
		(value.OpenMode != "panel" && value.OpenMode != "modal" && value.OpenMode != "fullscreen") {
		return UserPreferences{}, fmt.Errorf("%w: invalid Inbox preferences", domain.ErrInvalid)
	}

	seen := make(map[string]bool, len(value.PrimaryEvents))
	for _, eventType := range value.PrimaryEvents {
		if _, ok := inboxEventCategories[eventType]; !ok || seen[eventType] {
			return UserPreferences{}, fmt.Errorf("%w: invalid Inbox primary event type", domain.ErrInvalid)
		}

		seen[eventType] = true
	}

	return s.repository.UpdatePreferences(ctx, value, expectedVersion)
}

// texts returns the title and the body of a text code.
func texts(code string, params map[string]string) (title, body string) {
	return message.Text("notification."+code+".title", params), message.Text("notification."+code+".body", params)
}

func (s *Service) Create(
	ctx context.Context,
	value Notification,
) (Notification, error) {
	value.ID = strings.TrimSpace(value.ID)
	if value.ID == "" {
		generated := uuid.NewV7().String()

		value.ID = generated
	}

	if value.Code != "" {
		value.Title, value.Body = texts(value.Code, value.Params)
	}

	value.UserID = strings.ToLower(strings.TrimSpace(value.UserID))
	value.Title = strings.TrimSpace(value.Title)
	value.Body = strings.TrimSpace(value.Body)

	value.CreatedAt = value.CreatedAt.UTC()
	if value.CreatedAt.IsZero() {
		value.CreatedAt = s.clock.Now().UTC()
	}

	if value.SnoozedUntil != nil {
		value.SnoozedUntil = ptrTime(value.SnoozedUntil.UTC())
	}

	if err := value.Validate(); err != nil {
		return Notification{}, err
	}

	if err := s.repository.Create(ctx, value); err != nil {
		return Notification{}, err
	}

	return value, nil
}

func (s *Service) Notify(
	ctx context.Context,
	value Notification,
	sendPush bool,
) (Notification, error) {
	created, err := s.Create(ctx, value)
	if err != nil {
		return Notification{}, err
	}

	if sendPush && s.pusher != nil {
		_ = s.pusher.Send(
			ctx,
			created.UserID,
			created.Title,
			created.Body,
			created.Route,
			created.ID,
		)
	}

	return created, nil
}

// NotifyWithPushResult keeps the persisted notification even when Web Push fails,
// but returns the delivery error so diagnostic callers can report it.
func (s *Service) NotifyWithPushResult(
	ctx context.Context,
	value Notification,
) (Notification, error) {
	created, err := s.Create(ctx, value)
	if err != nil {
		return Notification{}, err
	}

	if s.pusher == nil {
		return created, errors.New("push sender is not configured")
	}

	if err := s.pusher.Send(ctx, created.UserID, created.Title, created.Body, created.Route, created.ID); err != nil {
		return created, fmt.Errorf("send test push: %w", err)
	}

	return created, nil
}

func (s *Service) MarkRead(ctx context.Context, userID, id string) error {
	return s.repository.MarkRead(
		ctx,
		strings.ToLower(strings.TrimSpace(userID)),
		strings.TrimSpace(id),
		s.clock.Now().UTC(),
	)
}

func (s *Service) MarkAllRead(ctx context.Context, userID string) error {
	return s.repository.MarkAllRead(
		ctx,
		strings.ToLower(strings.TrimSpace(userID)),
		s.clock.Now().UTC(),
	)
}

func (s *Service) Archive(ctx context.Context, userID, id string) error {
	return s.repository.Archive(
		ctx,
		strings.ToLower(strings.TrimSpace(userID)),
		strings.TrimSpace(id),
		s.clock.Now().UTC(),
	)
}

func ptrTime(value time.Time) *time.Time { return &value }

func (s *Service) SetRead(ctx context.Context, userID, id string, read bool) error {
	return s.repository.SetRead(
		ctx,
		strings.ToLower(strings.TrimSpace(userID)),
		strings.TrimSpace(id),
		read,
		s.clock.Now().UTC(),
	)
}

func (s *Service) Snooze(ctx context.Context, userID, id string, until time.Time) error {
	until = until.UTC()
	if !until.After(s.clock.Now().UTC()) {
		return message.SnoozeInPast.As(domain.ErrInvalid)
	}

	return s.repository.Snooze(ctx, strings.ToLower(strings.TrimSpace(userID)), strings.TrimSpace(id), until)
}

func (s *Service) Restore(ctx context.Context, userID, id string) error {
	return s.repository.Restore(ctx, strings.ToLower(strings.TrimSpace(userID)), strings.TrimSpace(id))
}

// NotifyInboxEvent records a generic activity in the existing durable Inbox.
func (s *Service) NotifyInboxEvent(ctx context.Context, event InboxEvent) (Notification, error) {
	sourceID := strings.TrimSpace(event.SourceEventID)
	userID := strings.ToLower(strings.TrimSpace(event.UserID))
	eventType := strings.TrimSpace(event.Type)

	category, supported := inboxEventCategories[eventType]
	if !supported || sourceID == "" || userID == "" || strings.TrimSpace(event.ItemID) == "" {
		return Notification{}, fmt.Errorf("%w: invalid Inbox event identity or type", domain.ErrInvalid)
	}

	createdAt := event.CreatedAt.UTC()
	if event.CreatedAt.IsZero() {
		createdAt = s.clock.Now().UTC()
	}
	// The persisted source key is recipient-scoped because one source event can
	// legitimately notify several users and Mongo enforces global uniqueness.
	workspaceID := strings.TrimSpace(event.WorkspaceID)
	if workspaceID == "" {
		return Notification{}, fmt.Errorf("%w: Inbox workspace is required", domain.ErrInvalid)
	}

	if event.Code != "" {
		event.Title, event.Body = texts(event.Code, event.Params)
	}

	recipientSourceID := userID + "/" + workspaceID + "/" + sourceID
	digest := sha256.Sum256([]byte(recipientSourceID))

	value := Notification{
		ID: "event-" + hex.EncodeToString(digest[:16]), UserID: userID,
		Type: eventType, Severity: SeverityInfo, Title: strings.TrimSpace(event.Title),
		Body: strings.TrimSpace(event.Body), Route: event.Route, SourceEventID: recipientSourceID,
		CreatedAt: createdAt, WorkspaceID: strings.TrimSpace(event.WorkspaceID),
		ItemID: strings.TrimSpace(event.ItemID), Context: event.Context, Category: category,
		Code: event.Code, Params: event.Params,
	}
	if err := value.Validate(); err != nil {
		return Notification{}, err
	}

	inserted, err := s.repository.CreateIfAbsent(ctx, value)
	if err != nil || !inserted || s.pusher == nil {
		return value, err
	}

	for range maxPushAttempts {
		err = s.pusher.Send(ctx, value.UserID, value.Title, value.Body, value.Route, value.ID)
		if err == nil {
			return value, nil
		}

		if ctx.Err() != nil {
			return value, fmt.Errorf("send Inbox event push: %w", ctx.Err())
		}
	}

	return value, fmt.Errorf("send Inbox event push after %d attempts: %w", maxPushAttempts, err)
}

// NotifyOccurrence adapts one due recurrence occurrence to the existing Inbox
// notification and Web Push flow. The rule/occurrence key defines identity;
// recurrence rule storage and calculation remain outside this adapter.
func (s *Service) NotifyOccurrence(
	ctx context.Context,
	event RecurrenceOccurrence,
) (Notification, error) {
	ruleID := strings.TrimSpace(event.RuleID)

	occurrenceAt := event.OccurrenceAt.UTC()
	if ruleID == "" || occurrenceAt.IsZero() || event.DueAt.IsZero() ||
		strings.TrimSpace(event.WorkspaceID) == "" || strings.TrimSpace(event.ItemID) == "" {
		return Notification{}, fmt.Errorf(
			"%w: recurrence occurrence identity and due date are required",
			domain.ErrInvalid,
		)
	}

	now := s.clock.Now().UTC()
	if event.DueAt.UTC().After(now) ||
		(event.SnoozedUntil != nil && event.SnoozedUntil.UTC().After(now)) {
		return Notification{}, nil
	}

	sourceEventID := ruleID + "/" + occurrenceAt.Format(time.RFC3339Nano)
	digest := sha256.Sum256([]byte(sourceEventID))

	value := Notification{
		ID:            "recurrence-" + hex.EncodeToString(digest[:16]),
		UserID:        strings.ToLower(strings.TrimSpace(event.UserID)),
		Type:          "recurrence.due",
		Severity:      SeverityInfo,
		Title:         strings.TrimSpace(event.Title),
		Body:          strings.TrimSpace(event.Body),
		Route:         event.Route,
		SourceEventID: sourceEventID,
		CreatedAt:     s.clock.Now().UTC(),
		WorkspaceID:   strings.TrimSpace(event.WorkspaceID),
		ItemID:        strings.TrimSpace(event.ItemID),
		Context:       event.Context,
		Category:      inboxCategoryPrimary,
	}
	if err := value.Validate(); err != nil {
		return Notification{}, err
	}

	inserted, err := s.repository.CreateIfAbsent(ctx, value)
	if err != nil {
		return Notification{}, err
	}

	if !inserted || s.pusher == nil {
		return value, nil
	}

	var sendErr error
	for range maxPushAttempts {
		sendErr = s.pusher.Send(
			ctx, value.UserID, value.Title, value.Body, value.Route, value.ID,
		)
		if sendErr == nil {
			return value, nil
		}

		if ctx.Err() != nil {
			return value, fmt.Errorf("send recurrence push: %w", ctx.Err())
		}
	}

	return value, fmt.Errorf("send recurrence push after %d attempts: %w", maxPushAttempts, sendErr)
}
