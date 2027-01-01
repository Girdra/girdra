package productivity

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type importedItemMemory struct {
	*prefixMemory
	imported []Item
}

func (m *importedItemMemory) CreateImportedItem(_ context.Context, item Item) error {
	m.imported = append(m.imported, item)
	m.items[item.ID] = item

	return nil
}

func TestCreateImportedItemPreservesPublicIDAndValidatesItem(t *testing.T) {
	repository := &importedItemMemory{
		prefixMemory: &prefixMemory{
			organizationMemory: &organizationMemory{
				lists: map[string]OrganizationList{
					"list": {
						ID: "list", OwnerID: "owner", Domain: "follow_up_list",
						Statuses: []ListStatus{{ID: "todo", Name: "To do", Group: StatusActive}},
					},
				},
				items: map[string]Item{}, fields: map[string]FieldDefinition{},
			},
			prefixes: map[string]bool{},
			numbers:  map[string]int{},
		},
	}
	service := NewOrganizationService(repository, organizationTestClock{})
	zone := time.FixedZone("source", 3600)
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, zone)
	updated := time.Date(2026, 2, 3, 4, 5, 6, 0, zone)
	input := Item{
		ID: "source-id", OwnerID: "source-owner", ListID: "source-list",
		PublicID: "HS-42", Type: "task", Title: "Plan the migration", Status: "To do",
		CreatedAt: created, UpdatedAt: updated, StatusChangedAt: updated, Version: 99,
	}

	got, err := service.CreateImportedItem(context.Background(), "owner", "list", input)
	if err != nil {
		t.Fatal(err)
	}

	if got.ID == "" || got.ID == input.ID || got.OwnerID != "owner" || got.ListID != "list" ||
		got.PublicID != "HS-42" || got.Version != 1 {
		t.Fatalf("imported identity = %+v", got)
	}

	if !got.CreatedAt.Equal(created) || got.CreatedAt.Location() != time.UTC ||
		!got.UpdatedAt.Equal(updated) || got.UpdatedAt.Location() != time.UTC ||
		!got.StatusChangedAt.Equal(updated) || got.StatusChangedAt.Location() != time.UTC {
		t.Fatalf("imported dates = %v, %v, %v", got.CreatedAt, got.UpdatedAt, got.StatusChangedAt)
	}

	if len(repository.imported) != 1 || repository.imported[0].PublicID != "HS-42" ||
		len(repository.numbers) != 0 {
		t.Fatalf("imported = %+v, allocated = %+v", repository.imported, repository.numbers)
	}

	for _, invalid := range []Item{
		{PublicID: "hs-42", Type: "task", Title: "Bad ID"},
		{PublicID: "HS-43", Type: "task", Title: "Bad status", Status: "Unknown"},
		{PublicID: "HS-44", Type: "task", Title: ""},
	} {
		_, err := service.CreateImportedItem(context.Background(), "owner", "list", invalid)
		if !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("import of %+v = %v, want invalid", invalid, err)
		}
	}

	if len(repository.imported) != 1 {
		t.Fatalf("invalid item was stored: %+v", repository.imported)
	}

	_, err = service.CreateImportedItem(context.Background(), "another-owner", "list", input)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another owner imported into the list: %v", err)
	}
}

func TestCreateImportedItemRequiresImportRepository(t *testing.T) {
	repository := &organizationMemory{
		lists: map[string]OrganizationList{
			"list": {ID: "list", OwnerID: "owner", Domain: "follow_up_list"},
		},
		items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}
	service := NewOrganizationService(repository, organizationTestClock{})

	_, err := service.CreateImportedItem(context.Background(), "owner", "list", Item{
		PublicID: "HS-42", Type: "task", Title: "Import",
	})
	if !errors.Is(err, domain.ErrInvalid) || len(repository.items) != 0 {
		t.Fatalf("import without repository = %v, items = %+v", err, repository.items)
	}
}
