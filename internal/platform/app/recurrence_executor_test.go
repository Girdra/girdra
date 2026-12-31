package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/productivity"
	"girdra.dev/girdra/internal/recurrence"
)

// recurrenceRepository holds one list; the embedded interface leaves out the
// methods the executor does not need.
type recurrenceRepository struct {
	productivity.OrganizationRepository
	list  productivity.OrganizationList
	items map[string]productivity.Item
}

func (r *recurrenceRepository) GetOrganizationList(
	context.Context, string, string,
) (productivity.OrganizationList, error) {
	return r.list, nil
}

func (r *recurrenceRepository) GetItem(_ context.Context, _, id string) (productivity.Item, error) {
	return r.items[id], nil
}

func (r *recurrenceRepository) ListItems(
	context.Context, string, string, productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	items := []productivity.Item{}
	for _, item := range r.items {
		items = append(items, item)
	}

	return items, nil
}

func (r *recurrenceRepository) CreateItem(_ context.Context, item productivity.Item) error {
	r.items[item.ID] = item

	return nil
}

func (r *recurrenceRepository) UpdateItem(_ context.Context, item productivity.Item) error {
	r.items[item.ID] = item

	return nil
}

func (*recurrenceRepository) NextItemPublicID(context.Context, string) (string, error) {
	return "HS-2", nil
}

func (*recurrenceRepository) ListFieldDefinitions(
	context.Context, string, string, productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	return nil, nil
}

// nextStatuses are the statuses given by the recurrence: to the item itself
// when it is reused, to the created ones otherwise.
func (r *recurrenceRepository) nextStatuses(strategy recurrence.Strategy) []string {
	statuses := []string{}

	for id, item := range r.items {
		if strategy == recurrence.ReuseTask || id != "item" {
			statuses = append(statuses, item.Status)
		}
	}

	return statuses
}

// executeRecurrence runs one scheduled occurrence for the only item of a list.
func executeRecurrence(
	statuses []productivity.ListStatus,
	nextStatus string,
	strategy recurrence.Strategy,
) (*recurrenceRepository, error) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	repository := &recurrenceRepository{
		list: productivity.OrganizationList{ID: "list", OwnerID: "owner", Name: "L", Statuses: statuses, Version: 1},
		items: map[string]productivity.Item{"item": {
			ID: "item", ListID: "list", OwnerID: "owner", Type: "task", Title: "Water", Version: 1, Status: "old",
		}},
	}
	rule := recurrence.Rule{
		ID: "rule", OwnerID: "owner", WorkspaceID: "space", Title: "Water",
		Target: recurrence.Task, TargetID: "item", ListID: "list",
		Timezone: "UTC", Strategy: strategy, NextStatus: nextStatus,
		Frequency: recurrence.Daily, Interval: 1, StartAt: start, Version: 1,
	}

	if strategy == recurrence.ReuseTask {
		rule.ItemID = "item"
	}

	executor := NewRecurrenceTaskExecutor(productivity.NewOrganizationService(repository, domain.UTCClock{}), nil)

	return repository, executor.Execute(
		context.Background(), rule, recurrence.Occurrence{RuleID: "rule", StartAt: start},
	)
}

func TestScheduledRecurrenceStartsInTheFirstActiveStatus(t *testing.T) {
	for name, test := range map[string]struct {
		statuses   []productivity.ListStatus
		nextStatus string
		want       string
	}{
		"built-in": {want: "Not started"},
		"English": {statuses: []productivity.ListStatus{
			{ID: "1", Name: "Done", Group: productivity.StatusDone},
			{ID: "2", Name: "To do", Group: productivity.StatusActive},
		}, want: "To do"},
		"French": {statuses: []productivity.ListStatus{
			{ID: "1", Name: "À faire", Group: productivity.StatusActive},
			{ID: "2", Name: "Terminé", Group: productivity.StatusDone},
		}, want: "À faire"},
		"custom": {statuses: []productivity.ListStatus{
			{ID: "1", Name: "À faire", Group: productivity.StatusClosed},
			{ID: "2", Name: "Lune", Group: productivity.StatusActive},
		}, want: "Lune"},
		"chosen in the rule": {nextStatus: "In progress", want: "In progress"},
		"no active status": {statuses: []productivity.ListStatus{
			{ID: "1", Name: "À faire", Group: productivity.StatusDone},
		}},
	} {
		for _, strategy := range []recurrence.Strategy{recurrence.ReuseTask, recurrence.NewTask} {
			t.Run(name+"/"+string(strategy), func(t *testing.T) {
				repository, err := executeRecurrence(test.statuses, test.nextStatus, strategy)
				if test.want == "" {
					if !errors.Is(err, domain.ErrInvalid) {
						t.Fatalf("got %v, want an invalid list", err)
					}

					return
				}

				if err != nil {
					t.Fatal(err)
				}

				if got := repository.nextStatuses(strategy); !slices.Equal(got, []string{test.want}) {
					t.Fatalf("next statuses = %q, want %q", got, test.want)
				}
			})
		}
	}
}
