package productivity

import (
	"context"
	"errors"
	"strings"
	"testing"

	"girdra.dev/girdra/internal/domain"
)

func TestNormalizeChecklistsAssignsIdentifiersAndTrims(t *testing.T) {
	checklists, err := NormalizeChecklists([]Checklist{
		{
			Name: "  ",
			Entries: []ChecklistEntry{
				{Text: "  Purger les radiateurs "},
				{ID: "kept", Text: "Changer le filtre", Checked: true},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	got := checklists[0]
	if got.ID == "" || got.Name != defaultChecklistItemName || got.Entries[0].ID == "" ||
		got.Entries[0].Text != "Purger les radiateurs" || got.Entries[1].ID != "kept" || !got.Entries[1].Checked {
		t.Fatalf("checklist mal normalisée: %+v", got)
	}

	if progress := ChecklistProgressOf(checklists); progress != (ChecklistProgress{Done: 1, Total: 2}) {
		t.Fatalf("progression inattendue: %+v", progress)
	}
}

func TestNormalizeChecklistsRejectsInvalidPayloads(t *testing.T) {
	cases := map[string][]Checklist{
		"ligne vide":           {{Name: "A", Entries: []ChecklistEntry{{Text: " "}}}},
		"identifiant dupliqué": {{ID: "x", Name: "A", Entries: []ChecklistEntry{{ID: "x", Text: "B"}}}},
		"ligne trop longue":    {{Name: "A", Entries: []ChecklistEntry{{Text: strings.Repeat("a", 501)}}}},
		"trop de checklists":   make([]Checklist, maxChecklistsPerItem+1),
	}

	for name, checklists := range cases {
		if _, err := NormalizeChecklists(checklists); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: erreur attendue, obtenu %v", name, err)
		}
	}

	if checklists, err := NormalizeChecklists(nil); err != nil || checklists != nil {
		t.Fatalf("nil doit rester nil: %v %v", checklists, err)
	}
}

func TestResetAndCopyChecklistsUntickWithoutMutatingSource(t *testing.T) {
	source := []Checklist{
		{ID: "c", Name: "Entretien", Entries: []ChecklistEntry{{ID: "e", Text: "Filtre", Checked: true}}},
	}

	reset := ResetChecklists(source)
	if reset[0].Entries[0].Checked || reset[0].Entries[0].ID != "e" || !source[0].Entries[0].Checked {
		t.Fatalf("réinitialisation incorrecte: %+v / source %+v", reset, source)
	}

	copied := CopyChecklists(source)
	if copied[0].ID != "" || copied[0].Entries[0].ID != "" || copied[0].Entries[0].Checked ||
		copied[0].Entries[0].Text != "Filtre" || source[0].ID != "c" {
		t.Fatalf("copie incorrecte: %+v", copied)
	}
}

func TestUpdateItemKeepsChecklistsUnlessProvided(t *testing.T) {
	repo := &organizationMemory{
		lists: map[string]OrganizationList{"list": {
			ID: "list", OwnerID: "owner", Name: "Maison", Domain: "follow_up_list", Version: 1,
			Visibility: VisibilityPrivate,
		}},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})
	ctx := context.Background()

	created, err := service.CreateItem(ctx, "owner", "list", Item{
		Type: "task", Title: "Entretien chaudière",
		Checklists: []Checklist{{Name: "Étapes", Entries: []ChecklistEntry{{Text: "Couper le gaz"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(created.Checklists) != 1 || created.Checklists[0].Entries[0].ID == "" {
		t.Fatalf("checklist non créée: %+v", created.Checklists)
	}

	edit := created
	edit.Checklists = nil
	edit.Title = "Entretien annuel"

	updated, err := service.UpdateItem(ctx, edit)
	if err != nil {
		t.Fatal(err)
	}

	if len(updated.Checklists) != 1 || updated.Checklists[0].ID != created.Checklists[0].ID {
		t.Fatalf("une modification sans checklist les a effacées: %+v", updated.Checklists)
	}

	edit = updated
	edit.Checklists = []Checklist{}

	cleared, err := service.UpdateItem(ctx, edit)
	if err != nil {
		t.Fatal(err)
	}

	if len(cleared.Checklists) != 0 {
		t.Fatalf("une liste vide doit retirer les checklists: %+v", cleared.Checklists)
	}
}
