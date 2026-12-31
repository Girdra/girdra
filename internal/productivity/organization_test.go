package productivity

import (
	"errors"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
)

func TestOrganizationListRequiresExplicitSharingMembers(t *testing.T) {
	err := (OrganizationList{
		OwnerID:    "owner",
		Name:       "Courses",
		Visibility: VisibilityShared,
		Version:    1,
	}).Validate()
	if err == nil || !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("la liste partagée vide doit être invalide: %v", err)
	}
}

func TestOrganizationListValidatesItemOpenMode(t *testing.T) {
	list := OrganizationList{
		OwnerID: "owner", Name: "Tâches", Domain: "follow_up_list", Visibility: VisibilityPrivate, Version: 1,
	}
	if err := list.Validate(); err != nil {
		t.Fatalf("mode historique omis doit rester valide: %v", err)
	}

	for _, mode := range []ItemOpenMode{ItemOpenPanel, ItemOpenModal, ItemOpenFullscreen} {
		list.ItemOpenMode = mode
		if err := list.Validate(); err != nil {
			t.Errorf("mode %q refusé: %v", mode, err)
		}
	}

	list.ItemOpenMode = ItemOpenMode("window")
	if err := list.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("mode inconnu accepté: %v", err)
	}
}

func TestOrganizationListValidatesPullRequestClosingStatus(t *testing.T) {
	list := OrganizationList{
		OwnerID: "owner", Name: "Développement", Domain: "follow_up_list",
		Visibility: VisibilityPrivate, Version: 1,
		Statuses: []ListStatus{
			{ID: "doing", Name: "En cours", Group: StatusActive},
			{ID: "testing", Name: "À tester", Group: StatusActive},
		},
		PullRequestClosingStatusID: "testing",
	}
	if err := list.Validate(); err != nil {
		t.Fatalf("statut de clôture PR existant rejeté: %v", err)
	}

	list.PullRequestClosingStatusID = "missing"
	if err := list.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("statut de clôture PR absent accepté: %v", err)
	}
}

func TestCustomFieldTypesAndAmountAreTyped(t *testing.T) {
	amount := int64(1250)

	field := FieldDefinition{
		OwnerID: "owner",
		ListID:  "list",
		Name:    "Prix",
		Type:    FieldAmount,
		Default: &CustomValue{Type: FieldAmount, Amount: &amount},
		Version: 1,
	}
	if err := field.Validate(); err != nil {
		t.Fatalf("champ montant valide rejeté: %v", err)
	}

	field.Type = FieldType("currency")
	if err := field.Validate(); err == nil {
		t.Fatal("type de champ inconnu accepté")
	}
}

func TestCustomFieldChoiceTypesRequireOptions(t *testing.T) {
	for _, fieldType := range []FieldType{FieldSelect, FieldMultiSelect} {
		field := FieldDefinition{
			OwnerID: "owner",
			ListID:  "list",
			Name:    "Étiquette",
			Type:    fieldType,
			Version: 1,
		}
		if err := field.Validate(); err == nil {
			t.Fatalf("le type %q accepte une définition sans choix", fieldType)
		}
	}
}

func TestStandardTagsFieldAcceptsAnEmptyCatalogueAndKeepsMultiSelectSeparate(t *testing.T) {
	tags := FieldDefinition{
		OwnerID: "owner", ListID: "list", Name: "Tags", Type: FieldTags,
		Options: []string{}, Provenance: "standard:tags", Version: 1,
	}
	if err := tags.Validate(); err != nil {
		t.Fatalf("empty standard tags catalogue rejected: %v", err)
	}

	tags.Options = []string{"Urgent", "Urgent"}
	if err := tags.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("duplicate tag accepted: %v", err)
	}

	multiSelect := FieldDefinition{
		OwnerID: "owner", ListID: "list", Name: "Choix", Type: FieldMultiSelect,
		Options: []string{"A", "B"}, Version: 1,
	}
	if err := multiSelect.Validate(); err != nil {
		t.Fatalf("generic multi-select changed by tags field: %v", err)
	}
}

func TestItemRejectsUncontrolledResourceDomain(t *testing.T) {
	item := Item{
		OwnerID:  "owner",
		ListID:   "list",
		Type:     "task",
		Title:    "Acheter",
		Version:  1,
		Resource: &ResourceRef{Domain: "unknown", ID: "42"},
	}
	if err := item.Validate(); err == nil {
		t.Fatal("ressource métier hors périmètre acceptée")
	}
}

func TestOrganizationListRejectsCommandAndShortcutCollisions(t *testing.T) {
	list := OrganizationList{
		OwnerID: "owner", Name: "Achats", Version: 1, Visibility: VisibilityPrivate,
		Commands: []ListCommand{
			{ID: "first", Label: "Créer", Kind: "create-item", ItemType: "purchase", Shortcut: "Alt+N"},
			{ID: "second", Label: "Ouvrir", Kind: "open-list", Shortcut: "alt+n"},
		},
	}
	if err := list.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("collision clavier acceptée: %v", err)
	}

	list.Commands = []ListCommand{{ID: "bad", Label: "Action non déclarée", Kind: "execute-anything"}}
	if err := list.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("commande non autorisée acceptée: %v", err)
	}
}

func TestProjectResolvedSourceUsesStableSystemFieldNamespaces(t *testing.T) {
	amount := int64(12345)
	date := time.Date(2026, time.November, 28, 9, 0, 0, 0, time.UTC)
	source := ResolvedSource{
		Available: true,
		Amount:    &amount,
		Date:      &date,
		Fields: map[string]CustomValue{
			"budgetMaxCents": {Type: FieldAmount, Amount: &amount},
		},
	}

	for _, listID := range []string{
		"achats", "devis", "paiements", "budgets", "patrimoine", "entretien", "referentiel",
		"system:achats",
	} {
		t.Run(listID, func(t *testing.T) {
			namespace, ok := SystemFieldNamespace(listID)
			if !ok {
				t.Fatalf("system list %q has no field namespace", listID)
			}

			projected := projectResolvedSource(Item{ListID: listID}, source)
			for _, fieldID := range []string{
				namespace + ":budgetMaxCents",
				namespace + ":amountCents",
				namespace + ":occurredAt",
			} {
				if _, ok := projected.Fields[fieldID]; !ok {
					t.Errorf("field %q was not projected", fieldID)
				}
			}
		})
	}

	custom := projectResolvedSource(Item{ListID: "ma-liste"}, source)
	if len(custom.Fields) != 0 {
		t.Fatalf("un custom list received system projections: %+v", custom.Fields)
	}
}
