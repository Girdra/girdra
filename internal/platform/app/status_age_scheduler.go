package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/workflow"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

const (
	statusAgeSchedulerInterval = time.Minute
	statusAgePageSize          = 100
	statusAgeRunTimeout        = 50 * time.Second
)

type StatusAgeScheduler struct {
	organization *productivity.OrganizationService
	workflows    *workflow.Service
	runtime      *settings.Controller
	clock        domain.Clock
	logger       *zap.Logger
	cursorMu     sync.Mutex
	cursors      map[string]string
}

func NewStatusAgeScheduler(
	organization *productivity.OrganizationService,
	workflows *workflow.Service,
	runtime *settings.Controller,
	clock domain.Clock,
	logger *zap.Logger,
) *StatusAgeScheduler {
	return &StatusAgeScheduler{
		organization: organization,
		workflows:    workflows,
		runtime:      runtime,
		clock:        clock,
		logger:       logger,
		cursors:      make(map[string]string),
	}
}

func (s *StatusAgeScheduler) Run(lifecycle fx.Lifecycle) {
	var (
		cancel context.CancelFunc
		done   chan struct{}
	)

	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			ctx, stop := context.WithCancel(context.Background()) //nolint:gosec // Fx cancels this scheduler on stop.

			cancel, done = stop, make(chan struct{})
			go s.loop(ctx, done)

			return nil
		},
		OnStop: func(ctx context.Context) error {
			if cancel == nil {
				return nil
			}

			cancel()

			select {
			case <-done:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	})
}

func (s *StatusAgeScheduler) loop(ctx context.Context, done chan<- struct{}) {
	defer close(done)

	ticker := time.NewTicker(statusAgeSchedulerInterval)
	defer ticker.Stop()

	for {
		runCtx, cancel := context.WithTimeout(ctx, statusAgeRunTimeout)
		if err := s.runOnce(runCtx); err != nil && ctx.Err() == nil {
			s.logger.Error("status-age workflow processing failed", zap.Error(err))
		}

		cancel()

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *StatusAgeScheduler) runOnce(ctx context.Context) error {
	current := s.runtime.Current()
	if current == nil {
		return nil
	}

	owner := strings.ToLower(strings.TrimSpace(current.State.Settings.AllowedGoogleEmail))
	if current.State.Settings.AuthDisabled {
		owner = "development@local"
	}

	if owner == "" {
		return nil
	}

	now := s.clock.Now().UTC()

	spaces, err := s.organization.ListSpaces(ctx, owner, productivity.OrganizationFilter{Archived: boolPointer(false)})
	if err != nil {
		return err
	}

	adapter := workflow.NewDeadlineAdapter(s.workflows)
	seenScans := make(map[string]bool)

	var dispatchErr error
	for _, space := range spaces {
		dispatchErr = errorsJoin(dispatchErr, s.runWorkspace(ctx, owner, space.ID, now, adapter, seenScans))
	}

	return dispatchErr
}

func (s *StatusAgeScheduler) runWorkspace(
	ctx context.Context,
	owner, workspace string,
	now time.Time,
	adapter *workflow.DeadlineAdapter,
	seenScans map[string]bool,
) error {
	definitions, err := s.workflows.List(ctx, owner, workspace, false)
	if err != nil {
		return err
	}

	var runErr error

	for _, definition := range definitions {
		if !definition.Active || definition.ArchivedAt != nil {
			continue
		}

		for _, trigger := range definition.Triggers {
			if trigger.Kind != workflow.StatusAge {
				continue
			}

			runErr = errorsJoin(runErr, s.runStatusAgeTrigger(
				ctx, owner, workspace, definition, trigger, now, adapter, seenScans,
			))
		}
	}

	return runErr
}

func (s *StatusAgeScheduler) runStatusAgeTrigger(
	ctx context.Context,
	owner, workspace string,
	definition workflow.Workflow,
	trigger workflow.Trigger,
	now time.Time,
	adapter *workflow.DeadlineAdapter,
	seenScans map[string]bool,
) error {
	if trigger.Source != "productivity" || trigger.Event != "status_age" {
		return fmt.Errorf("workflow %s has an invalid status-age source", definition.ID)
	}

	list, err := s.organization.GetList(ctx, owner, trigger.LocationID)
	if err != nil {
		return err
	}

	if list.SpaceID != workspace || list.IsArchived() {
		return fmt.Errorf("status-age workflow %s points outside its active workspace list", definition.ID)
	}

	cursorKey := statusAgeCursorKey(workspace, trigger)
	if seenScans[cursorKey] {
		return nil
	}

	seenScans[cursorKey] = true

	return s.scanStatusAgeItems(ctx, owner, workspace, trigger, now, adapter, cursorKey)
}

func (s *StatusAgeScheduler) scanStatusAgeItems(
	ctx context.Context,
	owner, workspace string,
	trigger workflow.Trigger,
	now time.Time,
	adapter *workflow.DeadlineAdapter,
	cursorKey string,
) error {
	cutoff := now.Add(-time.Duration(trigger.Days) * 24 * time.Hour)
	cursor := s.statusAgeCursor(cursorKey)

	for {
		page, err := s.organization.ListStatusAgeItems(
			ctx, owner, trigger.LocationID, trigger.Status, cutoff, cursor, statusAgePageSize,
		)
		if err != nil {
			return err
		}

		if err = s.dispatchStatusAgePage(ctx, owner, workspace, trigger, now, adapter, page.Items); err != nil {
			return err
		}

		if !page.HasMore {
			s.setStatusAgeCursor(cursorKey, "")

			return nil
		}

		if page.NextCursor == "" || page.NextCursor == cursor {
			return fmt.Errorf("status-age item cursor did not advance")
		}

		cursor = page.NextCursor
		s.setStatusAgeCursor(cursorKey, cursor)
	}
}

func (s *StatusAgeScheduler) dispatchStatusAgePage(
	ctx context.Context,
	owner, workspace string,
	trigger workflow.Trigger,
	now time.Time,
	adapter *workflow.DeadlineAdapter,
	items []productivity.Item,
) error {
	for _, item := range items {
		occurrence := workflow.DeadlineOccurrence{
			OwnerID: owner, WorkspaceID: workspace,
			Source: trigger.Source, Event: trigger.Event,
			ItemID: item.ID, LocationID: item.ListID, Status: item.Status,
			AgeDays:    trigger.Days,
			Attributes: statusAgeAttributes(item),
			Identity:   statusAgeOccurrenceIdentity(item, trigger.Days),
			DueAt:      item.StatusChangedAt.Add(time.Duration(trigger.Days) * 24 * time.Hour),
			Inputs:     statusAgeInputs(item),
		}
		if err := adapter.Dispatch(ctx, occurrence, now); err != nil {
			return err
		}
	}

	return nil
}

func statusAgeOccurrenceIdentity(item productivity.Item, days int) string {
	return strings.Join([]string{
		"status-age", item.ListID, item.ID, item.Status,
		item.StatusChangedAt.UTC().Format(time.RFC3339Nano), strconv.Itoa(days),
	}, ":")
}

func statusAgeCursorKey(workspaceID string, trigger workflow.Trigger) string {
	return strings.Join([]string{
		workspaceID, trigger.LocationID, trigger.Status, strconv.Itoa(trigger.Days),
	}, ":")
}

func (s *StatusAgeScheduler) statusAgeCursor(key string) string {
	s.cursorMu.Lock()
	defer s.cursorMu.Unlock()

	return s.cursors[key]
}

func (s *StatusAgeScheduler) setStatusAgeCursor(key, cursor string) {
	s.cursorMu.Lock()
	defer s.cursorMu.Unlock()

	if cursor == "" {
		delete(s.cursors, key)

		return
	}

	s.cursors[key] = cursor
}

func statusAgeAttributes(item productivity.Item) map[string]string {
	attributes := map[string]string{
		"id": item.ID, "publicId": item.PublicID, "listId": item.ListID,
		"title": item.Title, "type": item.Type, "status": item.Status, "owner": item.Owner,
	}

	for id, value := range item.Fields {
		switch value.Type {
		case productivity.FieldText:
			attributes[id] = value.Text
		case productivity.FieldSelect:
			attributes[id] = value.Option
		case productivity.FieldNumber:
			if value.Number != nil {
				attributes[id] = strconv.FormatFloat(*value.Number, 'f', -1, 64)
			}
		case productivity.FieldCheckbox:
			if value.Checkbox != nil {
				attributes[id] = strconv.FormatBool(*value.Checkbox)
			}
		}
	}

	return attributes
}

func statusAgeInputs(item productivity.Item) map[string]workflow.Value {
	return map[string]workflow.Value{
		"itemId": {Type: workflow.String, Literal: item.ID},
		"listId": {Type: workflow.String, Literal: item.ListID},
		"status": {Type: workflow.String, Literal: item.Status},
		"title":  {Type: workflow.String, Literal: item.Title},
		"type":   {Type: workflow.String, Literal: item.Type},
		"owner":  {Type: workflow.String, Literal: item.Owner},
		"itemVersion": {
			Type: workflow.Number, Literal: float64(item.Version),
		},
		"statusChangedAt": {
			Type: workflow.Date, Literal: item.StatusChangedAt.UTC(),
		},
	}
}

func boolPointer(value bool) *bool { return &value }

func errorsJoin(current, next error) error {
	if next == nil {
		return current
	}

	if current == nil {
		return next
	}

	return fmt.Errorf("%w; %w", current, next)
}
