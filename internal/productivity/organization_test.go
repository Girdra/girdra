package productivity

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

func TestOrganizationListRequiresExplicitSharingMembers(t *testing.T) {
	err := (OrganizationList{
		OwnerID:    "owner",
		Name:       "Courses",
		Visibility: VisibilityShared,
		Version:    1,
	}).Validate()
	if err == nil || !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("an empty shared list must be invalid: %v", err)
	}
}

func TestOrganizationListValidatesItemOpenMode(t *testing.T) {
	list := OrganizationList{
		OwnerID: "owner", Name: "Tasks", Domain: "follow_up_list", Visibility: VisibilityPrivate, Version: 1,
	}
	if err := list.Validate(); err != nil {
		t.Fatalf("mode historique omis doit rester valide: %v", err)
	}

	for _, mode := range []ItemOpenMode{ItemOpenPanel, ItemOpenModal, ItemOpenFullscreen} {
		list.ItemOpenMode = mode
		if err := list.Validate(); err != nil {
			t.Errorf("mode %q was refused: %v", mode, err)
		}
	}

	list.ItemOpenMode = ItemOpenMode("window")
	if err := list.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown mode was accepted: %v", err)
	}
}

func TestOrganizationListValidatesPullRequestClosingStatus(t *testing.T) {
	list := OrganizationList{
		OwnerID: "owner", Name: "Development", Domain: "follow_up_list",
		Visibility: VisibilityPrivate, Version: 1,
		Statuses: []ListStatus{
			{ID: "doing", Name: "En cours", Group: StatusActive},
			{ID: "testing", Name: "In review", Group: StatusActive},
		},
		PullRequestClosingStatusID: "testing",
	}
	if err := list.Validate(); err != nil {
		t.Fatalf("existing pull request closing status was rejected: %v", err)
	}

	list.PullRequestClosingStatusID = "missing"
	if err := list.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("missing pull request closing status was accepted: %v", err)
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
		t.Fatalf("valid amount field was rejected: %v", err)
	}

	field.Type = FieldType("currency")
	if err := field.Validate(); err == nil {
		t.Fatal("unknown field type was accepted")
	}
}

func TestCustomFieldChoiceTypesRequireOptions(t *testing.T) {
	for _, fieldType := range []FieldType{FieldSelect, FieldMultiSelect} {
		field := FieldDefinition{
			OwnerID: "owner",
			ListID:  "list",
			Name:    "Label",
			Type:    fieldType,
			Version: 1,
		}
		if err := field.Validate(); err == nil {
			t.Fatalf("type %q accepted a definition without choices", fieldType)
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
		t.Fatal("out-of-scope business resource was accepted")
	}
}

func TestOrganizationListRejectsCommandAndShortcutCollisions(t *testing.T) {
	list := OrganizationList{
		OwnerID: "owner", Name: "Achats", Version: 1, Visibility: VisibilityPrivate,
		Commands: []ListCommand{
			{ID: "first", Label: "Create", Kind: "create-item", ItemType: "purchase", Shortcut: "Alt+N"},
			{ID: "second", Label: "Ouvrir", Kind: "open-list", Shortcut: "alt+n"},
		},
	}
	if err := list.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("keyboard collision was accepted: %v", err)
	}

	list.Commands = []ListCommand{{ID: "bad", Label: "Undeclared action", Kind: "execute-anything"}}
	if err := list.Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unauthorized command was accepted: %v", err)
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
