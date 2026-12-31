package itemcompletion

import (
	"context"
	"errors"
	"fmt"
	"time"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/productivity"
	"girdra.dev/girdra/internal/recurrence"
)

type Service struct {
	organization *productivity.OrganizationService
	recurrences  *recurrence.Service
	clock        domain.Clock
}

func New(
	organization *productivity.OrganizationService,
	recurrences *recurrence.Service,
	clock domain.Clock,
) *Service {
	service := &Service{organization: organization, recurrences: recurrences, clock: clock}
	if organization != nil {
		organization.SetStatusChangeNotifier(service)
	}

	return service
}

// StatusChanged applies a task rule configured to create its next task when
// the item enters a chosen status. It is wired into the shared organization
// service so HTTP, MCP and workflow status mutations use the same path.
func (s *Service) StatusChanged(
	ctx context.Context,
	previous, updated productivity.Item,
) (productivity.Item, bool, error) {
	return s.ApplyStatusTransition(ctx, updated.OwnerID, previous, updated)
}

func (s *Service) Complete(
	ctx context.Context,
	owner, itemID string,
	version uint64,
	occurredAt time.Time,
) (productivity.Item, error) {
	if occurredAt.IsZero() {
		occurredAt = s.clock.Now().UTC()
	}

	item, err := s.organization.GetItem(ctx, owner, itemID)
	if err != nil {
		return productivity.Item{}, err
	}

	if item.Version != version {
		return productivity.Item{}, domain.ErrConflict
	}

	return s.complete(ctx, owner, item, occurredAt, false)
}

// CompleteExisting applies recurrence to an item whose status mutation has
// already been persisted by the caller. It is used when a normal status change
// reaches a done or closed status.
func (s *Service) CompleteExisting(
	ctx context.Context,
	owner string,
	item productivity.Item,
	occurredAt time.Time,
) (productivity.Item, error) {
	return s.complete(ctx, owner, item, occurredAt, true)
}

// ApplyStatusTransition creates the next task when an item enters the status
// configured on its recurrence rule. The occurrence key is the persisted
// status-change timestamp, so retrying the same transition reuses its task.
func (s *Service) ApplyStatusTransition(
	ctx context.Context,
	owner string,
	previous productivity.Item,
	updated productivity.Item,
) (productivity.Item, bool, error) {
	if previous.Status == updated.Status || s.recurrences == nil {
		return updated, false, nil
	}

	rule, err := s.ruleForItem(ctx, owner, updated.ID)
	if err != nil || rule.ID == "" || rule.TriggerStatus == "" ||
		rule.TriggerStatus != updated.Status || updated.StatusChangedAt.IsZero() {
		return updated, false, err
	}

	if rule.Paused {
		return updated, true, nil
	}

	if updated.StatusChangedAt.Before(rule.CreatedAt) {
		return updated, false, nil
	}

	occurrence, _, err := s.recurrences.GenerateForStatus(
		ctx, owner, rule.ID, updated.StatusChangedAt,
	)
	if err != nil {
		return productivity.Item{}, false, err
	}

	if occurrence.RuleID == "" {
		return updated, true, nil
	}

	next, ok := rule.OccurrenceStart(updated.StatusChangedAt.Add(time.Nanosecond))
	if !ok {
		return updated, true, nil
	}

	list, err := s.organization.GetList(ctx, owner, updated.ListID)
	if err != nil {
		return productivity.Item{}, false, err
	}

	nextStatus := rule.NextStatus
	if nextStatus == "" {
		nextStatus = statusInGroup(list.EffectiveStatuses(), productivity.StatusActive)
	}

	if nextStatus == "" {
		return productivity.Item{}, false, fmt.Errorf("%w: aucun statut actif dans la liste", domain.ErrInvalid)
	}

	_, err = s.createNextTask(ctx, owner, updated, rule, occurrence, next, nextStatus, true)
	if err != nil {
		return productivity.Item{}, false, err
	}

	return updated, true, nil
}

// CompleteExistingForStatus preserves normal task completion for the rules
// whose trigger remains completion, and routes only configured status rules
// through ApplyStatusTransition.
func (s *Service) CompleteExistingForStatus(
	ctx context.Context,
	owner string,
	previous, updated productivity.Item,
	occurredAt time.Time,
) (productivity.Item, error) {
	transition, triggered, err := s.ApplyStatusTransition(ctx, owner, previous, updated)
	if err != nil || triggered {
		return transition, err
	}

	return s.CompleteExisting(ctx, owner, updated, occurredAt)
}

func (s *Service) HasActiveRecurrence(
	ctx context.Context,
	owner, itemID string,
) (bool, error) {
	if s.recurrences == nil {
		return false, nil
	}

	rules, err := s.recurrences.ListOwned(ctx, owner, recurrence.Task, itemID, boolPointer(false))
	if err != nil {
		return false, err
	}

	return len(rules) > 0, nil
}

func (s *Service) HasCompletionRecurrence(ctx context.Context, owner, itemID string) (bool, error) {
	if s.recurrences == nil {
		return false, nil
	}

	rules, err := s.recurrences.ListOwned(ctx, owner, recurrence.Task, itemID, boolPointer(false))
	if err != nil {
		return false, err
	}

	for _, rule := range rules {
		if rule.TriggerStatus == "" {
			return true, nil
		}
	}

	return false, nil
}

// SyncDueDate moves the recurrence anchor when the currently targeted task is
// rescheduled from the item editor or list. Completed historical items do not
// have an active rule and are intentionally ignored.
func (s *Service) SyncDueDate(
	ctx context.Context,
	owner string,
	current, updated productivity.Item,
) error {
	if sameDueAt(current.DueAt, updated.DueAt) || s.recurrences == nil {
		return nil
	}

	if updated.DueAt == nil {
		return fmt.Errorf("%w: une tâche récurrente doit conserver une échéance", domain.ErrInvalid)
	}

	rule, err := s.ruleForItem(ctx, owner, updated.ID)
	if err != nil || rule.ID == "" {
		return err
	}

	rule.StartAt = updated.DueAt.UTC()
	_, err = s.recurrences.Save(ctx, rule)

	return err
}

func (s *Service) complete(
	ctx context.Context,
	owner string,
	item productivity.Item,
	occurredAt time.Time,
	persisted bool,
) (productivity.Item, error) {
	if occurredAt.IsZero() {
		occurredAt = s.clock.Now().UTC()
	}

	list, err := s.organization.GetList(ctx, owner, item.ListID)
	if err != nil {
		return productivity.Item{}, err
	}

	now := occurredAt.UTC()
	item.CompletedAt = &now
	statuses := list.EffectiveStatuses()

	item.Status = statusInGroup(statuses, productivity.StatusDone)
	if item.Status == "" {
		item.Status = statusInGroup(statuses, productivity.StatusClosed)
	}

	if item.Status == "" {
		return productivity.Item{}, fmt.Errorf("%w: aucun statut terminé ou fermé dans la liste", domain.ErrInvalid)
	}

	rule, err := s.ruleForItem(ctx, owner, item.ID)
	if err != nil {
		return productivity.Item{}, err
	}

	if rule.TriggerStatus != "" {
		return s.persistCompleted(ctx, item, persisted)
	}

	if rule.ID == "" {
		return s.persistCompleted(ctx, item, persisted)
	}

	cursor := now
	if item.DueAt != nil && item.DueAt.After(cursor) {
		cursor = item.DueAt.UTC()
	}

	next, ok := rule.OccurrenceStart(cursor.Add(time.Nanosecond))
	if !ok {
		return s.persistCompleted(ctx, item, persisted)
	}

	occurrence, _, err := s.recurrences.GenerateOwned(ctx, owner, rule.ID, cursor.Add(time.Nanosecond))
	if err != nil {
		return productivity.Item{}, err
	}

	if occurrence.RuleID == "" {
		return s.persistCompleted(ctx, item, persisted)
	}

	nextStatus := rule.NextStatus
	if nextStatus == "" {
		nextStatus = statusInGroup(statuses, productivity.StatusActive)
		if nextStatus == "" {
			return productivity.Item{}, fmt.Errorf("%w: aucun statut actif dans la liste", domain.ErrInvalid)
		}
	}

	if rule.Strategy == recurrence.ReuseTask {
		item.Status = nextStatus
		item.DueAt = &next
		item.CompletedAt = nil
		// Each occurrence starts with its checklists unticked.
		item.Checklists = productivity.ResetChecklists(item.Checklists)

		return s.organization.UpdateItem(ctx, item)
	}

	if rule.Strategy != recurrence.NewTask {
		return productivity.Item{}, domain.ErrInvalid
	}

	return s.createNextTask(
		ctx, owner, item, rule, occurrence, next, nextStatus, persisted,
	)
}

func (s *Service) ruleForItem(
	ctx context.Context,
	owner, itemID string,
) (recurrence.Rule, error) {
	if s.recurrences == nil {
		return recurrence.Rule{}, nil
	}

	rules, err := s.recurrences.ListOwned(
		ctx, owner, recurrence.Task, itemID, boolPointer(false),
	)
	if err != nil {
		return recurrence.Rule{}, err
	}

	if len(rules) > 1 {
		return recurrence.Rule{}, domain.ErrInvalid
	}

	if len(rules) == 0 {
		return recurrence.Rule{}, nil
	}

	return rules[0], nil
}

func (s *Service) persistCompleted(
	ctx context.Context,
	item productivity.Item,
	persisted bool,
) (productivity.Item, error) {
	if persisted {
		return item, nil
	}

	return s.organization.UpdateItem(ctx, item)
}

func (s *Service) createNextTask(
	ctx context.Context,
	owner string,
	item productivity.Item,
	rule recurrence.Rule,
	occurrence recurrence.Occurrence,
	next time.Time,
	nextStatus string,
	persisted bool,
) (productivity.Item, error) {
	updated := item

	var err error
	if !persisted {
		updated, err = s.organization.UpdateItem(ctx, item)
		if err != nil {
			return productivity.Item{}, err
		}
	}

	provenance := "recurrence:" + rule.ID + ":" + occurrence.StartAt.UTC().Format(time.RFC3339Nano)
	idempotencyKey := "recurrence-task:" + rule.ID + ":" + occurrence.StartAt.UTC().Format(time.RFC3339Nano)

	items, err := s.organization.ListItems(ctx, owner, item.ListID, productivity.OrganizationFilter{})
	if err != nil {
		return productivity.Item{}, err
	}

	var nextItem productivity.Item

	for _, candidate := range items {
		if candidate.Provenance == provenance {
			nextItem = candidate

			break
		}
	}

	if nextItem.ID == "" {
		nextItem, err = s.organization.CreateItem(ctx, owner, item.ListID, productivity.Item{
			Type:                   item.Type,
			Title:                  item.Title,
			Description:            item.Description,
			Status:                 nextStatus,
			ParentID:               item.ParentID,
			DueAt:                  &next,
			Owner:                  item.Owner,
			Assignees:              item.Assignees,
			Resource:               item.Resource,
			Fields:                 item.Fields,
			ShowPullRequestBadge:   item.ShowPullRequestBadge,
			Checklists:             productivity.CopyChecklists(item.Checklists),
			Provenance:             provenance,
			IdempotencyKey:         idempotencyKey,
			IdempotencyFingerprint: idempotencyKey,
		})
		if err != nil {
			nextItem, err = s.organization.GetItemByIdempotencyKey(ctx, owner, item.ListID, idempotencyKey)
			if err != nil || errors.Is(err, domain.ErrNotFound) {
				return productivity.Item{}, err
			}
		}
	}

	if _, err = s.recurrences.RebindTarget(
		ctx, owner, rule.ID, rule.Version, nextItem.ID,
	); err != nil {
		return productivity.Item{}, err
	}

	return updated, nil
}

func statusInGroup(
	statuses []productivity.ListStatus,
	group productivity.StatusGroup,
) string {
	for _, status := range statuses {
		if status.Group == group {
			return status.Name
		}
	}

	return ""
}

func boolPointer(value bool) *bool { return &value }

func sameDueAt(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == right
	}

	return left.Equal(*right)
}
