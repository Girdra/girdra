package itemcompletion

// French status labels are intentional: completion rules must not depend on their displayed names.

import (
	"context"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/recurrence"
)

func TestCompletionAndRecurrenceDoNotDependOnStatusNames(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)

	for name, names := range map[string][3]string{
		"English": {"To do", "In review", "Done"},
		"French":  {"À faire", "En revue", "Terminé"},
		"custom":  {"Terminé", "Mars", "Lune"},
	} {
		prepare := func(strategy recurrence.Strategy) (*completionRepository, *completionRuleRepository, *Service) {
			repository := newCompletionRepository(start)
			repository.list.Statuses = []productivity.ListStatus{
				{Name: names[0], Group: productivity.StatusActive},
				{Name: names[1], Group: productivity.StatusActive},
				{Name: names[2], Group: productivity.StatusDone},
			}
			repository.items["item-1"] = completionItem(1, names[0])
			rules := &completionRuleRepository{rule: completionRule(start, strategy)}

			return repository, rules, newCompletionService(
				repository, rules, &completionOccurrenceRepository{}, start,
			)
		}
		nextStatus := func(repository *completionRepository) string {
			for id, item := range repository.items {
				if id != "item-1" {
					return item.Status
				}
			}

			return ""
		}

		t.Run(name+"/new task", func(t *testing.T) {
			repository, _, service := prepare(recurrence.NewTask)

			completed, err := service.Complete(context.Background(), "owner", "item-1", 1, start)
			if err != nil || completed.Status != names[2] || nextStatus(repository) != names[0] {
				t.Fatalf("completed = %q, next = %q, %v", completed.Status, nextStatus(repository), err)
			}
		})

		t.Run(name+"/reused task", func(t *testing.T) {
			_, _, service := prepare(recurrence.ReuseTask)

			reopened, err := service.Complete(context.Background(), "owner", "item-1", 1, start)
			if err != nil || reopened.Status != names[0] || reopened.CompletedAt != nil {
				t.Fatalf("reopened = %+v, %v", reopened, err)
			}
		})

		t.Run(name+"/status trigger", func(t *testing.T) {
			repository, rules, service := prepare(recurrence.NewTask)
			rules.rule.TriggerStatus = names[1]

			previous := repository.items["item-1"]
			updated := previous
			updated.Status, updated.StatusChangedAt = names[1], start.Add(time.Hour)

			_, triggered, err := service.ApplyStatusTransition(context.Background(), "owner", previous, updated)
			if err != nil || !triggered || nextStatus(repository) != names[0] {
				t.Fatalf("triggered = %v, next = %q, %v", triggered, nextStatus(repository), err)
			}
		})
	}
}
