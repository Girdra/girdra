package api

import (
	"context"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/recurrence"
)

type recurrenceRuleFields struct {
	ID             string               `json:"id,omitempty"`
	OwnerID        string               `json:"ownerId,omitempty"`
	WorkspaceID    string               `json:"workspaceId"`
	Target         recurrence.Target    `json:"target"`
	TargetID       string               `json:"targetId"`
	ItemID         string               `json:"itemId,omitempty"`
	ListID         string               `json:"listId"`
	Title          string               `json:"title"`
	Body           string               `json:"body,omitempty"`
	Route          string               `json:"route,omitempty"`
	Timezone       string               `json:"timezone"`
	Strategy       recurrence.Strategy  `json:"strategy"`
	NextStatus     string               `json:"nextStatus,omitempty"`
	TriggerStatus  string               `json:"triggerStatus,omitempty"`
	Frequency      recurrence.Frequency `json:"frequency"`
	Interval       int                  `json:"interval"`
	Weekdays       []time.Weekday       `json:"weekdays,omitempty"`
	DayOfMonth     int                  `json:"dayOfMonth,omitempty"`
	Position       *recurrence.Position `json:"position,omitempty"`
	Month          time.Month           `json:"month,omitempty"`
	CalendarDates  []time.Time          `json:"calendarDates,omitempty"`
	StartAt        time.Time            `json:"startAt"`
	EndAt          *time.Time           `json:"endAt,omitempty"`
	MaxCount       int                  `json:"maxCount,omitempty"`
	Paused         bool                 `json:"paused,omitempty"`
	Version        uint64               `json:"version,omitempty"`
	IdempotencyKey string               `json:"idempotencyKey,omitempty" maxLength:"200"`
}
type (
	recurrenceRuleInput  struct{ Body recurrenceRuleFields }
	recurrenceRuleOutput struct{ Body recurrence.Rule }
)

type recurrenceRuleUpdateInput struct {
	ID   string `path:"id"`
	Body recurrenceRuleFields
}

type recurrenceOccurrenceInput struct {
	ID   string `path:"id"`
	Body struct {
		From time.Time `json:"from"`
	}
}
type recurrenceOccurrenceOutput struct {
	Body struct {
		Occurrence recurrence.Occurrence `json:"occurrence"`
		Created    bool                  `json:"created"`
	}
}

func (h *Handler) createRecurrenceRule(ctx context.Context, in *recurrenceRuleInput) (*recurrenceRuleOutput, error) {
	return h.saveRecurrenceRule(ctx, uuid.NewV7().String(), in.Body)
}

func (h *Handler) updateRecurrenceRule(
	ctx context.Context,
	in *recurrenceRuleUpdateInput,
) (*recurrenceRuleOutput, error) {
	return h.saveRecurrenceRule(ctx, in.ID, in.Body)
}

func (h *Handler) saveRecurrenceRule(
	ctx context.Context,
	id string,
	in recurrenceRuleFields,
) (*recurrenceRuleOutput, error) {
	if h.recurrences == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	if in.TriggerStatus != "" {
		list, listErr := h.organization.GetList(ctx, owner, in.ListID)
		if listErr != nil {
			return nil, problem(listErr)
		}

		found := false

		for _, status := range list.EffectiveStatuses() {
			if status.Name == in.TriggerStatus {
				found = true

				break
			}
		}

		if !found {
			return nil, problem(domain.ErrInvalid)
		}
	}

	value, err := h.recurrences.Save(ctx, recurrence.Rule{
		ID: id, OwnerID: owner, WorkspaceID: in.WorkspaceID,
		Target: in.Target, TargetID: in.TargetID, ItemID: in.ItemID, ListID: in.ListID,
		Title: in.Title, Body: in.Body, Route: in.Route, Timezone: in.Timezone,
		Strategy: in.Strategy, NextStatus: in.NextStatus, CalendarDates: in.CalendarDates,
		TriggerStatus: in.TriggerStatus,
		Frequency:     in.Frequency,
		Interval:      in.Interval, Weekdays: in.Weekdays, DayOfMonth: in.DayOfMonth,
		Position: in.Position, Month: in.Month, StartAt: in.StartAt, EndAt: in.EndAt,
		MaxCount: in.MaxCount, Paused: in.Paused, Version: in.Version,
		IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		return nil, problem(err)
	}

	return &recurrenceRuleOutput{Body: value}, nil
}

func (h *Handler) generateRecurrenceOccurrence(
	ctx context.Context,
	in *recurrenceOccurrenceInput,
) (*recurrenceOccurrenceOutput, error) {
	if h.recurrences == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	value, created, err := h.recurrences.GenerateOwned(ctx, owner, in.ID, in.Body.From)
	if err != nil {
		return nil, problem(err)
	}

	out := &recurrenceOccurrenceOutput{}
	out.Body.Occurrence, out.Body.Created = value, created

	return out, nil
}

// recurrenceRuleBody is the camelCase view of a rule served by the read and lifecycle routes.
type recurrenceRuleBody struct {
	ID            string               `json:"id"`
	WorkspaceID   string               `json:"workspaceId"`
	Target        recurrence.Target    `json:"target"`
	TargetID      string               `json:"targetId"`
	ItemID        string               `json:"itemId"`
	ListID        string               `json:"listId"`
	Title         string               `json:"title"`
	Timezone      string               `json:"timezone"`
	Strategy      recurrence.Strategy  `json:"strategy"`
	NextStatus    string               `json:"nextStatus"`
	TriggerStatus string               `json:"triggerStatus"`
	Frequency     recurrence.Frequency `json:"frequency"`
	Interval      int                  `json:"interval"`
	Weekdays      []time.Weekday       `json:"weekdays"`
	DayOfMonth    int                  `json:"dayOfMonth"`
	Position      *recurrence.Position `json:"position"`
	Month         time.Month           `json:"month"`
	CalendarDates []time.Time          `json:"calendarDates"`
	StartAt       time.Time            `json:"startAt"`
	EndAt         *time.Time           `json:"endAt"`
	MaxCount      int                  `json:"maxCount"`
	Paused        bool                 `json:"paused"`
	Version       uint64               `json:"version"`
	ArchivedAt    *time.Time           `json:"archivedAt"`
	CreatedAt     time.Time            `json:"createdAt"`
	UpdatedAt     time.Time            `json:"updatedAt"`
}

func recurrenceRuleBodyOf(v recurrence.Rule) recurrenceRuleBody {
	weekdays := v.Weekdays
	if weekdays == nil {
		weekdays = []time.Weekday{}
	}

	dates := v.CalendarDates
	if dates == nil {
		dates = []time.Time{}
	}

	return recurrenceRuleBody{
		ID: v.ID, WorkspaceID: v.WorkspaceID, Target: v.Target, TargetID: v.TargetID, ItemID: v.ItemID,
		ListID: v.ListID, Title: v.Title, Timezone: v.Timezone, Strategy: v.Strategy,
		NextStatus: v.NextStatus, TriggerStatus: v.TriggerStatus,
		Frequency: v.Frequency, Interval: v.Interval, Weekdays: weekdays,
		DayOfMonth: v.DayOfMonth, Position: v.Position, Month: v.Month, CalendarDates: dates,
		StartAt: v.StartAt, EndAt: v.EndAt, MaxCount: v.MaxCount, Paused: v.Paused,
		Version: v.Version, ArchivedAt: v.ArchivedAt, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
}

type recurrenceRulesQuery struct {
	Target   recurrence.Target `query:"target"   enum:"task,invoice"`
	TargetID string            `query:"targetId"`
	Archived string            `query:"archived" enum:"true,false"`
}

type (
	recurrenceBodyOutput     struct{ Body recurrenceRuleBody }
	recurrenceBodyListOutput struct{ Body []recurrenceRuleBody }
)

type recurrenceVersionInput struct {
	ID   string `path:"id"`
	Body struct {
		Version uint64 `json:"version" minimum:"1"`
	}
}

type recurrencePreviewInput struct {
	Body struct {
		Rule  recurrenceRuleFields `json:"rule"`
		From  time.Time            `json:"from,omitempty"`
		Count int                  `json:"count,omitempty" minimum:"0" maximum:"24"`
	}
}

type recurrencePreviewOutput struct {
	Body struct {
		Occurrences []time.Time `json:"occurrences"`
	}
}

func (h *Handler) listRecurrenceRules(
	ctx context.Context,
	in *recurrenceRulesQuery,
) (*recurrenceBodyListOutput, error) {
	if h.recurrences == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	archived, err := optionalBool(in.Archived)
	if err != nil {
		return nil, problem(err)
	}

	rules, err := h.recurrences.ListOwned(ctx, owner, in.Target, in.TargetID, archived)
	if err != nil {
		return nil, problem(err)
	}

	out := &recurrenceBodyListOutput{Body: make([]recurrenceRuleBody, len(rules))}
	for i := range rules {
		out.Body[i] = recurrenceRuleBodyOf(rules[i])
	}

	return out, nil
}

func (h *Handler) getRecurrenceRule(ctx context.Context, in *idInput) (*recurrenceBodyOutput, error) {
	if h.recurrences == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	rule, err := h.recurrences.GetOwned(ctx, owner, in.ID)
	if err != nil {
		return nil, problem(err)
	}

	return &recurrenceBodyOutput{Body: recurrenceRuleBodyOf(rule)}, nil
}

func (h *Handler) pauseRecurrenceRule(ctx context.Context, in *recurrenceVersionInput) (*recurrenceBodyOutput, error) {
	return h.recurrenceLifecycle(ctx, in, func(id string, version uint64) (recurrence.Rule, error) {
		return h.recurrences.SetPaused(ctx, id, version, true)
	})
}

func (h *Handler) resumeRecurrenceRule(ctx context.Context, in *recurrenceVersionInput) (*recurrenceBodyOutput, error) {
	return h.recurrenceLifecycle(ctx, in, func(id string, version uint64) (recurrence.Rule, error) {
		return h.recurrences.SetPaused(ctx, id, version, false)
	})
}

func (h *Handler) archiveRecurrenceRule(
	ctx context.Context,
	in *recurrenceVersionInput,
) (*recurrenceBodyOutput, error) {
	return h.recurrenceLifecycle(ctx, in, func(id string, version uint64) (recurrence.Rule, error) {
		return h.recurrences.Archive(ctx, id, version)
	})
}

func (h *Handler) restoreRecurrenceRule(
	ctx context.Context,
	in *recurrenceVersionInput,
) (*recurrenceBodyOutput, error) {
	return h.recurrenceLifecycle(ctx, in, func(id string, version uint64) (recurrence.Rule, error) {
		return h.recurrences.Restore(ctx, id, version)
	})
}

// recurrenceLifecycle applies a lifecycle change to a rule its caller owns.
func (h *Handler) recurrenceLifecycle(
	ctx context.Context,
	in *recurrenceVersionInput,
	change func(id string, version uint64) (recurrence.Rule, error),
) (*recurrenceBodyOutput, error) {
	if h.recurrences == nil {
		return nil, problem(domain.ErrNotFound)
	}

	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	if _, err = h.recurrences.GetOwned(ctx, owner, in.ID); err != nil {
		return nil, problem(err)
	}

	rule, err := change(in.ID, in.Body.Version)
	if err != nil {
		return nil, problem(err)
	}

	return &recurrenceBodyOutput{Body: recurrenceRuleBodyOf(rule)}, nil
}

// previewRecurrence lists the next occurrences of a draft rule: the client never recomputes them.
func (h *Handler) previewRecurrence(_ context.Context, in *recurrencePreviewInput) (*recurrencePreviewOutput, error) {
	owner, err := h.currentUserID()
	if err != nil {
		return nil, problem(err)
	}

	b := in.Body.Rule

	from := in.Body.From
	if from.IsZero() {
		from = b.StartAt
	}

	occurrences, err := recurrence.Preview(recurrence.Rule{
		OwnerID: owner, WorkspaceID: b.WorkspaceID, Target: b.Target, TargetID: b.TargetID,
		ItemID: b.ItemID, ListID: b.ListID, Title: b.Title, Timezone: b.Timezone,
		Strategy: b.Strategy, NextStatus: b.NextStatus, TriggerStatus: b.TriggerStatus,
		Frequency: b.Frequency, Interval: b.Interval,
		Weekdays: b.Weekdays, DayOfMonth: b.DayOfMonth, Position: b.Position, Month: b.Month,
		CalendarDates: b.CalendarDates, StartAt: b.StartAt, EndAt: b.EndAt, MaxCount: b.MaxCount,
	}, from, in.Body.Count)
	if err != nil {
		return nil, problem(err)
	}

	out := &recurrencePreviewOutput{}
	out.Body.Occurrences = occurrences

	if out.Body.Occurrences == nil {
		out.Body.Occurrences = []time.Time{}
	}

	return out, nil
}
