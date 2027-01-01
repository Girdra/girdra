package mcp

import (
	"context"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/recurrence"
)

type recurrenceSaveIn struct {
	ID            string               `json:"id,omitempty"`
	WorkspaceID   string               `json:"workspaceId"`
	Target        recurrence.Target    `json:"target"`
	TargetID      string               `json:"targetId"`
	ItemID        string               `json:"itemId,omitempty"`
	ListID        string               `json:"listId"`
	Title         string               `json:"title"`
	Body          string               `json:"body,omitempty"`
	Route         string               `json:"route,omitempty"`
	Timezone      string               `json:"timezone"`
	Strategy      recurrence.Strategy  `json:"strategy"`
	NextStatus    string               `json:"nextStatus,omitempty"`
	TriggerStatus string               `json:"triggerStatus,omitempty"`
	Frequency     recurrence.Frequency `json:"frequency"`
	Interval      int                  `json:"interval"`
	Weekdays      []time.Weekday       `json:"weekdays,omitempty"`
	DayOfMonth    int                  `json:"dayOfMonth,omitempty"`
	Position      *recurrence.Position `json:"position,omitempty"`
	Month         time.Month           `json:"month,omitempty"`
	CalendarDates []time.Time          `json:"calendarDates,omitempty"`
	StartAt       time.Time            `json:"startAt"`
	EndAt         *time.Time           `json:"endAt,omitempty"`
	MaxCount      int                  `json:"maxCount,omitempty"`
	Paused        bool                 `json:"paused,omitempty"`
	Version       uint64               `json:"version,omitempty"`
}

type recurrenceGenerateIn struct {
	ID   string    `json:"id"`
	From time.Time `json:"from"`
}

func (s *Services) recurrenceTools() {
	if s.recurrences == nil {
		return
	}

	add(
		s,
		"girdra_save_recurrence_rule",
		"Create or update a recurrence rule with a version check.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in recurrenceSaveIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			if in.TriggerStatus != "" {
				if s.organization == nil {
					return nil, domain.ErrNotFound
				}

				list, listErr := s.organization.GetList(ctx, owner, in.ListID)
				if listErr != nil {
					return nil, listErr
				}

				found := false

				for _, status := range list.EffectiveStatuses() {
					if status.Name == in.TriggerStatus {
						found = true

						break
					}
				}

				if !found {
					return nil, domain.ErrInvalid
				}
			}

			id := in.ID
			if id == "" {
				id = uuid.NewV7().String()
			}

			return s.recurrences.Save(ctx, recurrence.Rule{
				ID: id, OwnerID: owner, WorkspaceID: in.WorkspaceID,
				Target: in.Target, TargetID: in.TargetID, ItemID: in.ItemID, ListID: in.ListID,
				Title: in.Title, Body: in.Body, Route: in.Route, Timezone: in.Timezone,
				Strategy: in.Strategy, NextStatus: in.NextStatus,
				TriggerStatus: in.TriggerStatus, Frequency: in.Frequency,
				Interval: in.Interval, Weekdays: in.Weekdays, DayOfMonth: in.DayOfMonth,
				Position: in.Position, Month: in.Month, CalendarDates: in.CalendarDates,
				StartAt: in.StartAt, EndAt: in.EndAt, MaxCount: in.MaxCount,
				Paused: in.Paused, Version: in.Version,
			})
		},
	)
	add(
		s,
		"girdra_generate_recurrence_occurrence",
		"Generate the planned occurrence. Calling it again has no effect.",
		mcpauth.ScopeWrite,
		false,
		false,
		func(ctx context.Context, in recurrenceGenerateIn) (any, error) {
			owner, err := productivityOwner(ctx)
			if err != nil {
				return nil, err
			}

			value, created, err := s.recurrences.GenerateOwned(ctx, owner, in.ID, in.From)
			if err != nil {
				return nil, err
			}

			return map[string]any{"occurrence": value, "created": created}, nil
		},
	)
}
