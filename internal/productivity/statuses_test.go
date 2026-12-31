package productivity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
)

func newStatusService() (*OrganizationService, *organizationMemory) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{}, items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}

	return NewOrganizationService(repo, organizationTestClock{}), repo
}

func newStatusList(t *testing.T, s *OrganizationService, statuses []ListStatus) OrganizationList {
	t.Helper()

	list, err := s.CreateList(context.Background(), "owner", OrganizationList{Name: "Travaux", Statuses: statuses})
	if err != nil {
		t.Fatal(err)
	}

	return list
}

func newStatusItem(t *testing.T, s *OrganizationService, listID, title, status string) Item {
	t.Helper()

	item, err := s.CreateItem(context.Background(), "owner", listID, Item{Type: "task", Title: title, Status: status})
	if err != nil {
		t.Fatal(err)
	}

	return item
}

func TestEffectiveStatusesAreDefaultsExceptForProjectionLists(t *testing.T) {
	plain := OrganizationList{ID: "list"}
	got := plain.EffectiveStatuses()

	if len(got) != 3 || got[0].Name != "Not started" || got[2].Name != "Closed" ||
		got[2].Group != StatusClosed {
		t.Fatalf("defaults = %+v", got)
	}

	own := OrganizationList{ID: "list", Statuses: []ListStatus{{ID: "a", Name: "Idée", Group: StatusActive}}}
	if got = own.EffectiveStatuses(); len(got) != 1 || got[0].Name != "Idée" {
		t.Fatalf("own statuses ignored: %+v", got)
	}

	projected := (OrganizationList{ID: "ordinary-id", Capability: ListCapabilityProjected}).EffectiveStatuses()
	if len(projected) != 0 {
		t.Fatalf("projected lists must not offer workflow statuses: %+v", projected)
	}

	managedSystemList := OrganizationList{
		ID: "system:managed", Capability: ListCapabilityManaged,
		Statuses: []ListStatus{{ID: "open", Name: "Ouvert", Group: StatusActive}},
	}.EffectiveStatuses()
	if len(managedSystemList) != 1 || managedSystemList[0].Name != "Ouvert" {
		t.Fatalf("managed system list was treated as a projection: %+v", managedSystemList)
	}
}

func TestListStatusValidation(t *testing.T) {
	service, _ := newStatusService()
	ok := ListStatus{Name: "Idée", Group: StatusActive}
	tooMany := make([]ListStatus, maxListStatuses+1)

	for i := range tooMany {
		tooMany[i] = ListStatus{ID: string(rune('a' + i)), Name: strings.Repeat("x", i+1), Group: StatusActive}
	}

	invalid := map[string][]ListStatus{
		"nom vide": {{Name: " ", Group: StatusActive}},
		"nom trop long": {{
			Name: strings.Repeat("a", maxStatusNameLength+1), Group: StatusActive,
		}},
		"doublon insensible à la casse": {ok, {Name: "IDÉE", Group: StatusActive}},
		"couleur":                       {{Name: "A", Group: StatusActive, Color: "rouge vif"}},
		"groupe":                        {{Name: "A", Group: "autre"}},
		"trop de statuts":               tooMany,
	}

	for name, statuses := range invalid {
		t.Run(name, func(t *testing.T) {
			_, err := service.CreateList(context.Background(), "owner", OrganizationList{Name: "L", Statuses: statuses})
			if !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestCreateListGivesNewStatusesAnIdentityAndTrimsNames(t *testing.T) {
	service, _ := newStatusService()
	list := newStatusList(
		t,
		service,
		[]ListStatus{{Name: "  Idée ", Color: "#aabbcc"}, {Name: "Fait", Group: StatusDone}},
	)

	if len(list.Statuses) != 2 || list.Statuses[0].ID == "" || list.Statuses[0].Name != "Idée" ||
		list.Statuses[0].Group != StatusActive || list.Statuses[1].ID == list.Statuses[0].ID {
		t.Fatalf("statuts normalisés inattendus: %+v", list.Statuses)
	}
}

func TestUpdateListKeepsStatusesWhenOmittedAndReplacesThemWhenSent(t *testing.T) {
	service, _ := newStatusService()
	ctx := context.Background()
	list := newStatusList(t, service, []ListStatus{{Name: "Idée"}})

	kept, err := service.UpdateList(ctx, OrganizationList{
		ID: list.ID, OwnerID: "owner", Name: "Renommée", Visibility: VisibilityPrivate, Domain: list.Domain, Version: 1,
	})
	if err != nil || len(kept.Statuses) != 1 || kept.Statuses[0].Name != "Idée" {
		t.Fatalf("statuts perdus par une modification qui les omet: %+v, %v", kept.Statuses, err)
	}

	replaced, err := service.UpdateList(ctx, OrganizationList{
		ID: list.ID, OwnerID: "owner", Name: "Renommée", Visibility: VisibilityPrivate, Domain: list.Domain, Version: 2,
		Statuses: []ListStatus{{ID: list.Statuses[0].ID, Name: "Idée"}, {Name: "Prêt", Group: StatusDone}},
	})
	if err != nil || len(replaced.Statuses) != 2 || replaced.Statuses[1].ID == "" {
		t.Fatalf("statuts non remplacés: %+v, %v", replaced.Statuses, err)
	}
}

func TestRenamingAStatusRenamesItsItemsIncludingArchivedOnes(t *testing.T) {
	service, repo := newStatusService()
	ctx := context.Background()
	list := newStatusList(t, service, []ListStatus{{Name: "Idée"}, {Name: "Prêt"}})
	idea := newStatusItem(t, service, list.ID, "A", "Idée")
	ready := newStatusItem(t, service, list.ID, "B", "Prêt")
	archived := newStatusItem(t, service, list.ID, "C", "Idée")
	archivedItem := repo.items[archived.ID]
	now := time.Now()
	archivedItem.ArchivedAt = &now
	repo.items[archived.ID] = archivedItem

	_, err := service.UpdateList(ctx, OrganizationList{
		ID: list.ID, OwnerID: "owner", Name: "Travaux", Visibility: VisibilityPrivate, Domain: list.Domain, Version: 1,
		Statuses: []ListStatus{
			{ID: list.Statuses[0].ID, Name: "À étudier", Group: StatusActive},
			{ID: list.Statuses[1].ID, Name: "Prêt", Group: StatusActive},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if repo.items[idea.ID].Status != "À étudier" || repo.items[archived.ID].Status != "À étudier" {
		t.Fatalf("éléments non renommés: %q %q", repo.items[idea.ID].Status, repo.items[archived.ID].Status)
	}

	if repo.items[ready.ID].Status != "Prêt" || repo.items[ready.ID].Version != 1 {
		t.Fatalf("un élément d'un statut inchangé a été touché: %+v", repo.items[ready.ID])
	}

	if repo.items[idea.ID].Version != 2 {
		t.Fatalf("la version de l'élément renommé doit avancer: %d", repo.items[idea.ID].Version)
	}
}

func TestRenamingADefaultStatusFollowsItemsOfAListWithoutStoredStatuses(t *testing.T) {
	service, repo := newStatusService()
	list := newStatusList(t, service, nil)
	item := newStatusItem(t, service, list.ID, "A", "In progress")

	statuses := DefaultStatuses()
	statuses[1].Name = "En route"

	if _, err := service.UpdateList(context.Background(), OrganizationList{
		ID: list.ID, OwnerID: "owner", Name: "Travaux", Visibility: VisibilityPrivate, Domain: list.Domain,
		Version: 1, Statuses: statuses,
	}); err != nil {
		t.Fatal(err)
	}

	if repo.items[item.ID].Status != "En route" {
		t.Fatalf("statut par défaut renommé sans suivre l'élément: %q", repo.items[item.ID].Status)
	}
}

func TestNewItemsGoAfterTheLastOneWithRoomToInsertBetween(t *testing.T) {
	service, _ := newStatusService()
	list := newStatusList(t, service, nil)

	first := newStatusItem(t, service, list.ID, "A", "Not started")
	second := newStatusItem(t, service, list.ID, "B", "Not started")

	if first.Order != itemOrderStep || second.Order != 2*itemOrderStep {
		t.Fatalf("rangs = %d, %d", first.Order, second.Order)
	}

	explicit, err := service.CreateItem(context.Background(), "owner", list.ID,
		Item{Type: "task", Title: "C", Order: 7})
	if err != nil || explicit.Order != 7 {
		t.Fatalf("un rang explicite doit être respecté: %+v, %v", explicit, err)
	}
}

func TestNewItemWithoutStatusStartsInTheFirstColumn(t *testing.T) {
	service, _ := newStatusService()
	list := newStatusList(t, service, nil)

	item, err := service.CreateItem(context.Background(), "owner", list.ID, Item{Type: "task", Title: "A"})
	if err != nil || item.Status != "Not started" {
		t.Fatalf("statut initial = %q, %v", item.Status, err)
	}

	chosen, err := service.CreateItem(context.Background(), "owner", list.ID,
		Item{Type: "task", Title: "B", Status: "In progress"})
	if err != nil || chosen.Status != "In progress" {
		t.Fatalf("un statut explicite doit être respecté: %q, %v", chosen.Status, err)
	}
}

func TestBoardIsAnAcceptedViewKind(t *testing.T) {
	config := ViewConfiguration{
		Kind: ViewBoard, ListIDs: []string{"list-1"}, Columns: []ViewColumn{{Field: "title"}},
		GroupBy: "status", Density: configurationDensityComfortable,
	}
	if err := ValidateViewConfiguration(config); err != nil {
		t.Fatalf("board refusé: %v", err)
	}
}

func TestViewsAcceptCustomFieldColumnsAndSortsButRejectMalformedReferences(t *testing.T) {
	config := func(column, sort string) ViewConfiguration {
		return ViewConfiguration{
			Kind: ViewTable, ListIDs: []string{"list-1"}, Density: configurationDensityComfortable,
			Columns: []ViewColumn{{Field: "title"}, {Field: column}},
			Sorts:   []ViewSort{{Field: sort, Direction: "asc"}},
		}
	}

	if err := ValidateViewConfiguration(config("field:abc-123", "field:abc-123")); err != nil {
		t.Fatalf("champ ajouté refusé: %v", err)
	}

	for _, bad := range []string{"field:", "field:   ", "champ:abc", "field:" + strings.Repeat("x", 100)} {
		if ValidateViewConfiguration(config(bad, "title")) == nil {
			t.Fatalf("colonne %q acceptée", bad)
		}

		if ValidateViewConfiguration(config("title", bad)) == nil {
			t.Fatalf("tri %q accepté", bad)
		}
	}
}

func TestItemStatusMustBelongToDestinationList(t *testing.T) {
	ctx := context.Background()
	service, _ := newStatusService()
	source := newStatusList(t, service, nil)

	destination, err := service.CreateList(ctx, "owner", OrganizationList{
		OwnerID: "owner", Name: "Destination", Domain: "item", Visibility: VisibilityPrivate,
		Statuses: []ListStatus{{Name: "Prévu", Group: StatusActive}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.CreateItem(ctx, "owner", source.ID, Item{
		Type: "task", Title: "Invalide", Status: "À tester",
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("création avec statut inconnu : %v", err)
	}

	item := newStatusItem(t, service, source.ID, "Valide", "In progress")
	invalid := item

	invalid.Status = "À tester"
	if _, err = service.UpdateItem(ctx, invalid); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("modification avec statut inconnu : %v", err)
	}

	moved := item

	moved.ListID = destination.ID
	if _, err = service.UpdateItem(ctx, moved); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("déplacement avec statut absent de la destination : %v", err)
	}

	badStatus := "À tester"
	if _, err = service.BulkUpdateItems(ctx, "owner", source.ID,
		[]ItemVersion{{ID: item.ID, Version: item.Version}}, ItemBulkChanges{Status: &badStatus},
	); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("modification groupée avec statut inconnu : %v", err)
	}

	moved.Status = "Prévu"

	result, err := service.UpdateItem(ctx, moved)
	if err != nil || result.ListID != destination.ID || result.Status != "Prévu" {
		t.Fatalf("déplacement valide : %+v, %v", result, err)
	}
}
