package productivity

// French and historical status labels are intentional: these tests ensure business rules rely on status groups, not displayed names.

import (
	"context"
	"slices"
	"testing"
)

// statusVocabularies describe the same workflow with different names: every
// rule must give the same result for the three of them.
func statusVocabularies() map[string][]ListStatus {
	workflow := func(todo, doing, done, closed string) []ListStatus {
		return []ListStatus{
			{ID: "todo", Name: todo, Group: StatusActive},
			{ID: "doing", Name: doing, Group: StatusActive},
			{ID: "done", Name: done, Group: StatusDone},
			{ID: "closed", Name: closed, Group: StatusClosed},
		}
	}

	return map[string][]ListStatus{
		"English": workflow("To do", "In progress", "Done", "Closed"),
		"French":  workflow("À faire", "En cours", "Terminé", "Fermé"),
		// The final names of the old data are active here, on purpose.
		"custom": workflow("Terminé", "Done", "Lune", "Mars"),
	}
}

func TestStatusRulesDoNotDependOnNames(t *testing.T) {
	for name, statuses := range statusVocabularies() {
		t.Run(name, func(t *testing.T) {
			list := OrganizationList{Statuses: statuses}

			final := []bool{}
			for _, status := range statuses {
				final = append(final, IsFinalStatus(statuses, status.Name))
			}

			if !slices.Equal(final, []bool{false, false, true, true}) {
				t.Fatalf("final statuses = %v", final)
			}

			if closed := list.ClosedStatuses(); !slices.Equal(closed, []string{statuses[2].Name, statuses[3].Name}) {
				t.Fatalf("closed statuses = %v", closed)
			}

			for group, want := range map[StatusGroup]string{
				StatusActive: statuses[0].Name, StatusDone: statuses[2].Name, StatusClosed: statuses[3].Name,
			} {
				if got := FirstStatusName(statuses, group); got != want {
					t.Fatalf("first %s status = %q, want %q", group, got, want)
				}
			}
		})
	}
}

func TestBulkStatusChangeCompletesAndReopensWhateverTheNames(t *testing.T) {
	for name, statuses := range statusVocabularies() {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			service, repo := newStatusService()
			list := newStatusList(t, service, statuses)
			item := newStatusItem(t, service, list.ID, "A", "")

			if item.Status != statuses[0].Name {
				t.Fatalf("initial status = %q", item.Status)
			}

			for index, status := range list.Statuses {
				if _, err := service.BulkUpdateItems(ctx, "owner", list.ID,
					[]ItemVersion{{ID: item.ID, Version: repo.items[item.ID].Version}},
					ItemBulkChanges{Status: &status.Name},
				); err != nil {
					t.Fatal(err)
				}

				if completed := repo.items[item.ID].CompletedAt != nil; completed != (index >= 2) {
					t.Fatalf("%s: completed = %v", status.Name, completed)
				}
			}

			if _, err := service.BulkUpdateItems(ctx, "owner", list.ID,
				[]ItemVersion{{ID: item.ID, Version: repo.items[item.ID].Version}},
				ItemBulkChanges{Status: &statuses[1].Name},
			); err != nil || repo.items[item.ID].CompletedAt != nil {
				t.Fatalf("reopened item is still completed: %+v, %v", repo.items[item.ID], err)
			}
		})
	}
}

func TestDashboardProgressFollowsTheStatusGroups(t *testing.T) {
	for name, statuses := range statusVocabularies() {
		t.Run(name, func(t *testing.T) {
			items := []Item{}
			for _, status := range statuses {
				items = append(items, Item{ID: status.ID, ListID: "list", OwnerID: "owner", Status: status.Name})
			}

			repo := &dashboardMemoryRepo{
				dashboards: map[string]Dashboard{"dashboard": {
					ID: "dashboard", OwnerID: "owner", Name: "D", ListIDs: []string{"list"}, Version: 1,
					Widgets: []DashboardWidget{{ID: "progress", Title: "P", Kind: WidgetProgress}},
				}},
				lists: map[string]OrganizationList{
					"list": {ID: "list", OwnerID: "owner", Name: "L", Statuses: statuses, Version: 1},
				},
				items: map[string][]Item{"list": items},
			}

			model, err := NewService(repo, repo, clock{}).
				BuildDashboardReadModel(context.Background(), "owner", "dashboard")
			if err != nil || model.Widgets[0].Count != 4 || model.Widgets[0].Progress != 50 {
				t.Fatalf("progress = %+v, %v", model.Widgets, err)
			}
		})
	}
}

func TestLegacyStatusNamesAreReadOnlyWithoutADefinition(t *testing.T) {
	for name, want := range map[string]StatusGroup{
		"Terminé": StatusDone, "done": StatusDone, "Fermé": StatusClosed, " clôturé ": StatusClosed,
		"À faire": "", "Closed": "", "": "",
	} {
		if got := StatusGroupOf(nil, name); got != want {
			t.Errorf("undefined %q = %q, want %q", name, got, want)
		}
	}

	// A status stored before groups existed never completed an item.
	old := []ListStatus{{ID: "a", Name: "Terminé"}, {ID: "b", Name: "Fait", Group: StatusDone}}
	if IsFinalStatus(old, "Terminé") || FirstStatusName(old, StatusActive) != "Terminé" {
		t.Error("a defined status without a group must stay active")
	}
}

type defaultsMemory struct {
	*organizationMemory
	defaults ListDefaults
}

func (m defaultsMemory) ListDefaults(context.Context) (ListDefaults, error) { return m.defaults, nil }

func TestNewListsFollowTheDefaultsOfTheInstance(t *testing.T) {
	ctx := context.Background()
	_, memory := newStatusService()
	recorded := ListDefaults{
		Statuses:        statusVocabularies()["French"],
		PriorityOptions: []string{"Urgente", "Haute", "Normale", "Basse"},
	}
	service := NewOrganizationService(defaultsMemory{memory, recorded}, organizationTestClock{})

	list := newStatusList(t, service, nil)
	if !slices.Equal(list.Statuses, recorded.Statuses) {
		t.Fatalf("statuses = %+v", list.Statuses)
	}

	own := newStatusList(t, service, []ListStatus{{Name: "Idea"}})
	if len(own.Statuses) != 1 || own.Statuses[0].Name != "Idea" {
		t.Fatalf("own statuses replaced: %+v", own.Statuses)
	}

	list.Name = "Renamed"
	list.PriorityOptions = nil

	if _, err := service.UpdateList(ctx, list); err != nil {
		t.Fatal(err)
	}

	field, err := service.GetField(ctx, "owner", StandardPriorityFieldID(list.ID))
	if err != nil || !slices.Equal(field.Options, recorded.PriorityOptions) {
		t.Fatalf("priority options = %v, %v", field.Options, err)
	}

	item, err := service.CreateItem(ctx, "owner", list.ID, Item{
		Type: "task", Title: "A",
		Fields: map[string]CustomValue{field.ID: {Type: FieldSelect, Option: "Haute"}},
	})
	if err != nil || item.Status != "À faire" {
		t.Fatalf("item = %+v, %v", item, err)
	}
}

func TestBuiltInDefaultsAreEnglish(t *testing.T) {
	service, _ := newStatusService()
	list := newStatusList(t, service, nil)

	names := []string{}
	for _, status := range list.EffectiveStatuses() {
		names = append(names, status.Name)
	}

	if !slices.Equal(names, []string{"Not started", "In progress", "Closed"}) {
		t.Fatalf("statuses = %v", names)
	}

	field, err := service.GetField(context.Background(), "owner", StandardPriorityFieldID(list.ID))
	if err != nil || !slices.Equal(field.Options, []string{"Urgent", "High", "Normal", "Low"}) {
		t.Fatalf("priority options = %v, %v", field.Options, err)
	}
}
