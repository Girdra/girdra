package itemcompletion

import (
	"context"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/productivity"
	"girdra.dev/girdra/internal/recurrence"
)

func TestCompleteNewTaskCarriesRecurrenceToCreatedItem(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	repository := newCompletionRepository(start)
	repository.items["item-1"] = completionItem(1, "À faire")
	rules := &completionRuleRepository{rule: completionRule(start, recurrence.NewTask)}
	occurrences := &completionOccurrenceRepository{}
	service := newCompletionService(repository, rules, occurrences, start)

	updated, err := service.Complete(context.Background(), "owner", "item-1", 1, start)
	if err != nil {
		t.Fatal(err)
	}

	if updated.Status != "Terminé" || updated.Version != 2 {
		t.Fatalf("completed item was not persisted: %+v", updated)
	}

	var next productivity.Item

	for _, item := range repository.items {
		if item.ID != "item-1" {
			next = item
		}
	}

	if next.ID == "" || next.DueAt == nil ||
		!next.DueAt.Equal(time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("next item has the wrong date: %+v", next)
	}

	if rules.rule.TargetID != next.ID || rules.rule.Version != 2 {
		t.Fatalf("recurrence was not rebound to the next item: %+v", rules.rule)
	}
}

func TestCompleteNewTaskAdvancesFromFutureDueDate(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	today := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	dueAt := time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC)
	repository := newCompletionRepository(today)
	item := completionItem(1, "À faire")
	item.DueAt = timePointer(dueAt)
	repository.items[item.ID] = item
	rules := &completionRuleRepository{rule: completionRule(start, recurrence.NewTask)}
	service := newCompletionService(repository, rules, &completionOccurrenceRepository{}, today)

	if _, err := service.Complete(context.Background(), "owner", item.ID, item.Version, today); err != nil {
		t.Fatal(err)
	}

	var next productivity.Item

	for _, candidate := range repository.items {
		if candidate.ID != item.ID {
			next = candidate
		}
	}

	want := time.Date(2026, 1, 4, 9, 0, 0, 0, time.UTC)
	if next.DueAt == nil || !next.DueAt.Equal(want) {
		t.Fatalf("next item did not advance from the current due date: %+v", next)
	}
}

func TestCompleteExistingUsesClockWhenStatusChangeHasNoCompletionDate(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	repository := newCompletionRepository(now)
	item := completionItem(2, "Terminé")
	item.CompletedAt = nil
	item.DueAt = timePointer(start)
	repository.items[item.ID] = item
	rules := &completionRuleRepository{rule: completionRule(start, recurrence.ReuseTask)}
	service := newCompletionService(repository, rules, &completionOccurrenceRepository{}, now)

	updated, err := service.CompleteExisting(context.Background(), "owner", item, time.Time{})
	if err != nil {
		t.Fatal(err)
	}

	want := time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC)
	if updated.DueAt == nil || !updated.DueAt.Equal(want) {
		t.Fatalf("reused item has the wrong next date: %+v", updated)
	}

	if updated.CompletedAt != nil || updated.Status != "À faire" || updated.Version != 3 {
		t.Fatalf("reused item was not reopened coherently: %+v", updated)
	}
}

func TestSyncDueDateReschedulesTheActiveRule(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	next := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	repository := newCompletionRepository(start)
	current := completionItem(1, "À faire")
	current.DueAt = timePointer(start)
	repository.items[current.ID] = current
	rules := &completionRuleRepository{rule: completionRule(start, recurrence.ReuseTask)}
	service := newCompletionService(repository, rules, &completionOccurrenceRepository{}, start)
	updated := current
	updated.DueAt = timePointer(next)

	if err := service.SyncDueDate(context.Background(), "owner", current, updated); err != nil {
		t.Fatal(err)
	}

	if !rules.rule.StartAt.Equal(next) || rules.rule.Version != 2 {
		t.Fatalf("recurrence anchor was not rescheduled: %+v", rules.rule)
	}
}

func TestApplyStatusTransitionCreatesNextTaskOnceAndCopiesChecklistReset(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	entered := start.Add(3 * time.Hour)
	repository := newCompletionRepository(start)
	item := completionItem(1, "À faire")
	item.Description = "Contexte récurrent"
	item.Fields = map[string]productivity.CustomValue{"note": {Type: productivity.FieldText, Text: "préserver"}}
	item.Checklists = []productivity.Checklist{{
		Name:    "Contrôle",
		Entries: []productivity.ChecklistEntry{{Text: "Vérifier", Checked: true}},
	}}
	item.StatusChangedAt = start
	repository.items[item.ID] = item
	rule := completionRule(start, recurrence.NewTask)
	rule.TriggerStatus = "À tester"
	rule.CreatedAt = start.Add(-time.Hour)
	rules := &completionRuleRepository{rule: rule}
	service := newCompletionService(repository, rules, &completionOccurrenceRepository{}, start)
	updated := item
	updated.Status, updated.StatusChangedAt, updated.Version = "À tester", entered, 2

	next, triggered, err := service.ApplyStatusTransition(context.Background(), "owner", item, updated)
	if err != nil || !triggered {
		t.Fatalf("status transition = %+v, triggered=%v, err=%v", next, triggered, err)
	}

	if next.ID != item.ID {
		t.Fatalf("updated original = %s, want %s", next.ID, item.ID)
	}

	if len(repository.items) != 2 {
		t.Fatalf("created %d items, want original and one recurrence", len(repository.items))
	}

	if rules.rule.TargetID == item.ID || rules.rule.Version != 2 {
		t.Fatalf("recurrence was not rebound to the new item: %+v", rules.rule)
	}

	var created productivity.Item

	for id, candidate := range repository.items {
		if id != item.ID {
			created = candidate
		}
	}

	if created.Title != item.Title || created.Description != item.Description ||
		created.Fields["note"].Text != "préserver" || created.Status != "À faire" ||
		created.DueAt == nil || !created.DueAt.Equal(start.Add(24*time.Hour)) ||
		created.Checklists[0].Entries[0].Checked {
		t.Fatalf("new recurrence is not a reset copy: %+v", created)
	}

	if _, triggered, err := service.ApplyStatusTransition(
		context.Background(),
		"owner",
		item,
		updated,
	); err != nil || triggered || len(repository.items) != 2 {
		t.Fatalf("replayed transition must not create another occurrence: triggered=%v items=%d err=%v",
			triggered, len(repository.items), err)
	}
}

func TestApplyStatusTransitionRequiresEntryAndRespectsPausedRule(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	repository := newCompletionRepository(start)
	item := completionItem(1, "À faire")
	item.StatusChangedAt = start
	repository.items[item.ID] = item
	rule := completionRule(start, recurrence.NewTask)
	rule.TriggerStatus = "À tester"
	rule.Paused = true
	rule.CreatedAt = start.Add(-time.Hour)
	service := newCompletionService(
		repository,
		&completionRuleRepository{rule: rule},
		&completionOccurrenceRepository{},
		start,
	)

	edited := item

	edited.Description = "Contenu modifié sans changement de statut"
	if _, triggered, err := service.ApplyStatusTransition(
		context.Background(),
		"owner",
		item,
		edited,
	); err != nil || triggered || len(repository.items) != 1 {
		t.Fatalf("content-only edit must not trigger recurrence: triggered=%v items=%d err=%v",
			triggered, len(repository.items), err)
	}

	entered := edited
	entered.Status = rule.TriggerStatus
	entered.StatusChangedAt = start.Add(time.Hour)

	entered.Version++
	if _, triggered, err := service.ApplyStatusTransition(
		context.Background(),
		"owner",
		edited,
		entered,
	); err != nil || !triggered || len(repository.items) != 1 {
		t.Fatalf("paused recurrence must let the status change through without creating a task: "+
			"triggered=%v items=%d err=%v", triggered, len(repository.items), err)
	}
}

func completionItem(version uint64, status string) productivity.Item {
	return productivity.Item{
		ID: "item-1", ListID: "list-1", OwnerID: "owner", Type: "Tâche",
		Title: "Nettoyer", Status: status, Version: version,
		CreatedAt: time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC),
	}
}

func completionRule(start time.Time, strategy recurrence.Strategy) recurrence.Rule {
	rule := recurrence.Rule{
		ID: "rule-1", OwnerID: "owner", WorkspaceID: "workspace",
		Target: recurrence.Task, TargetID: "item-1", ListID: "list-1",
		Title: "Nettoyer", Timezone: "UTC", Strategy: strategy,
		Frequency: recurrence.Daily, Interval: 1, StartAt: start, Version: 1,
	}
	if strategy == recurrence.ReuseTask {
		rule.ItemID = "item-1"
	}

	return rule
}

func newCompletionService(
	repository *completionRepository,
	rules *completionRuleRepository,
	occurrences *completionOccurrenceRepository,
	now time.Time,
) *Service {
	organization := productivity.NewOrganizationService(repository, completionClock{now: now})
	recurrences := recurrence.NewService(rules, occurrences, completionClock{now: now})

	return New(organization, recurrences, completionClock{now: now})
}

type completionClock struct{ now time.Time }

func (c completionClock) Now() time.Time { return c.now }

type completionRepository struct {
	list  productivity.OrganizationList
	items map[string]productivity.Item
}

func newCompletionRepository(now time.Time) *completionRepository {
	return &completionRepository{
		list: productivity.OrganizationList{
			ID: "list-1", OwnerID: "owner", Name: "Entretien",
			Domain: "maintenance", Version: 1,
			Statuses: []productivity.ListStatus{
				{Name: "À faire", Group: productivity.StatusActive},
				{Name: "Terminé", Group: productivity.StatusDone},
			},
			CreatedAt: now, UpdatedAt: now,
		},
		items: map[string]productivity.Item{},
	}
}

func (r *completionRepository) CreateOrganizationList(context.Context, productivity.OrganizationList) error {
	return nil
}

func (r *completionRepository) GetOrganizationList(
	_ context.Context,
	owner, id string,
) (productivity.OrganizationList, error) {
	if r.list.OwnerID != owner || r.list.ID != id {
		return productivity.OrganizationList{}, domain.ErrNotFound
	}

	return r.list, nil
}

func (r *completionRepository) ListOrganizationLists(
	context.Context,
	string,
	productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	return []productivity.OrganizationList{r.list}, nil
}

func (r *completionRepository) UpdateOrganizationList(context.Context, productivity.OrganizationList) error {
	return nil
}

func (r *completionRepository) CreateItem(_ context.Context, item productivity.Item) error {
	r.items[item.ID] = item

	return nil
}

func (*completionRepository) NextItemPublicID(context.Context, string) (string, error) {
	return "HS-1", nil
}

func (r *completionRepository) GetItem(
	_ context.Context,
	owner, id string,
) (productivity.Item, error) {
	item, ok := r.items[id]
	if !ok || item.OwnerID != owner {
		return productivity.Item{}, domain.ErrNotFound
	}

	return item, nil
}

func (r *completionRepository) GetItemsByIDs(
	_ context.Context,
	owner string,
	ids []string,
) ([]productivity.Item, error) {
	items := make([]productivity.Item, 0, len(ids))
	for _, id := range ids {
		item, ok := r.items[id]
		if !ok || item.OwnerID != owner {
			return nil, domain.ErrNotFound
		}

		items = append(items, item)
	}

	return items, nil
}

func (r *completionRepository) ListItems(
	_ context.Context,
	owner, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	items := make([]productivity.Item, 0, len(r.items))
	for _, item := range r.items {
		if item.OwnerID == owner && item.ListID == listID {
			items = append(items, item)
		}
	}

	return items, nil
}

func (r *completionRepository) UpdateItem(_ context.Context, item productivity.Item) error {
	r.items[item.ID] = item

	return nil
}

func (r *completionRepository) BulkUpdateItems(_ context.Context, items []productivity.Item) error {
	for _, item := range items {
		current, ok := r.items[item.ID]
		if !ok || current.OwnerID != item.OwnerID || current.Version+1 != item.Version {
			return domain.ErrConflict
		}
	}

	for _, item := range items {
		r.items[item.ID] = item
	}

	return nil
}

func (r *completionRepository) CreateFieldDefinition(context.Context, productivity.FieldDefinition) error {
	return nil
}

func (r *completionRepository) GetFieldDefinition(
	context.Context,
	string,
	string,
) (productivity.FieldDefinition, error) {
	return productivity.FieldDefinition{}, domain.ErrNotFound
}

func (r *completionRepository) ListFieldDefinitions(
	context.Context,
	string,
	string,
	productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	return nil, nil
}

func (r *completionRepository) UpdateFieldDefinition(context.Context, productivity.FieldDefinition) error {
	return nil
}

type completionRuleRepository struct {
	rule recurrence.Rule
}

func (r *completionRuleRepository) Create(context.Context, recurrence.Rule) error {
	return nil
}

func (r *completionRuleRepository) Get(context.Context, string) (recurrence.Rule, error) {
	return r.rule, nil
}

func (r *completionRuleRepository) ListActive(context.Context) ([]recurrence.Rule, error) {
	return []recurrence.Rule{r.rule}, nil
}

func (r *completionRuleRepository) ListByTarget(
	_ context.Context,
	owner string,
	target recurrence.Target,
	targetID string,
) ([]recurrence.Rule, error) {
	if r.rule.OwnerID != owner || r.rule.Target != target || r.rule.TargetID != targetID {
		return nil, nil
	}

	return []recurrence.Rule{r.rule}, nil
}

func (r *completionRuleRepository) Update(_ context.Context, rule recurrence.Rule) error {
	r.rule = rule

	return nil
}

type completionOccurrenceRepository struct {
	occurrences []recurrence.Occurrence
}

func (r *completionOccurrenceRepository) CreateIfAbsent(
	_ context.Context,
	occurrence recurrence.Occurrence,
) (bool, error) {
	for _, existing := range r.occurrences {
		if existing.RuleID == occurrence.RuleID && existing.StartAt.Equal(occurrence.StartAt) {
			return false, nil
		}
	}

	r.occurrences = append(r.occurrences, occurrence)

	return true, nil
}

func (r *completionOccurrenceRepository) Get(
	_ context.Context,
	ruleID string,
	startAt time.Time,
) (recurrence.Occurrence, bool, error) {
	for _, occurrence := range r.occurrences {
		if occurrence.RuleID == ruleID && occurrence.StartAt.Equal(startAt) {
			return occurrence, true, nil
		}
	}

	return recurrence.Occurrence{}, false, nil
}

func (r *completionOccurrenceRepository) CountByRule(_ context.Context, ruleID string) (int, error) {
	count := 0

	for _, occurrence := range r.occurrences {
		if occurrence.RuleID == ruleID {
			count++
		}
	}

	return count, nil
}

func (r *completionOccurrenceRepository) LastByRule(_ context.Context, ruleID string) (time.Time, bool, error) {
	var last time.Time
	for _, occurrence := range r.occurrences {
		if occurrence.RuleID == ruleID && occurrence.StartAt.After(last) {
			last = occurrence.StartAt
		}
	}

	return last, !last.IsZero(), nil
}

func timePointer(value time.Time) *time.Time {
	return &value
}

func TestRecurrenceResetsChecklists(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	ticked := []productivity.Checklist{{
		ID: "checklist", Name: "Étapes",
		Entries: []productivity.ChecklistEntry{{ID: "entry", Text: "Purger", Checked: true}},
	}}

	for _, strategy := range []recurrence.Strategy{recurrence.ReuseTask, recurrence.NewTask} {
		repository := newCompletionRepository(start)
		item := completionItem(1, "À faire")
		item.Checklists = ticked
		repository.items[item.ID] = item
		rules := &completionRuleRepository{rule: completionRule(start, strategy)}
		service := newCompletionService(repository, rules, &completionOccurrenceRepository{}, start)

		updated, err := service.Complete(context.Background(), "owner", item.ID, 1, start)
		if err != nil {
			t.Fatal(err)
		}

		next := updated
		if strategy == recurrence.NewTask {
			if !updated.Checklists[0].Entries[0].Checked {
				t.Fatalf("l'occurrence terminée doit garder ses cases cochées: %+v", updated.Checklists)
			}

			for _, candidate := range repository.items {
				if candidate.ID != item.ID {
					next = candidate
				}
			}
		}

		if len(next.Checklists) != 1 || len(next.Checklists[0].Entries) != 1 ||
			next.Checklists[0].Entries[0].Checked || next.Checklists[0].Entries[0].Text != "Purger" {
			t.Fatalf("%s: checklist non réinitialisée: %+v", strategy, next.Checklists)
		}
	}
}

func TestCompleteUsesOnlyConfiguredTerminalStatuses(t *testing.T) {
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	repository := newCompletionRepository(now)
	repository.list.Statuses = []productivity.ListStatus{
		{Name: "À faire", Group: productivity.StatusActive},
		{Name: "Clos", Group: productivity.StatusClosed},
	}
	item := completionItem(1, "À faire")
	repository.items[item.ID] = item
	service := New(
		productivity.NewOrganizationService(repository, completionClock{now: now}),
		nil,
		completionClock{now: now},
	)

	updated, err := service.Complete(context.Background(), "owner", item.ID, 1, now)
	if err != nil || updated.Status != "Clos" {
		t.Fatalf("statut final = %q, erreur = %v", updated.Status, err)
	}

	repository.list.Statuses = repository.list.Statuses[:1]

	repository.items[item.ID] = item
	if _, err = service.Complete(context.Background(), "owner", item.ID, 1, now); err == nil {
		t.Fatal("une liste sans statut final ne doit pas recevoir un statut inventé")
	}

	if repository.items[item.ID].Version != 1 {
		t.Fatal("l’élément a été modifié malgré le refus")
	}
}
