package productivity

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

type prefixMemory struct {
	*organizationMemory
	defaults ListDefaults
	prefixes map[string]bool
	numbers  map[string]int
}

func (m *prefixMemory) ListDefaults(context.Context) (ListDefaults, error) { return m.defaults, nil }

func (m *prefixMemory) ListItemPrefixes(context.Context, string) ([]string, error) {
	return []string{"HS", "JWT"}, nil
}

func (m *prefixMemory) CreateItemPrefix(_ context.Context, _, prefix string) error {
	m.prefixes[prefix] = true

	return nil
}

func (m *prefixMemory) HasItemPrefix(_ context.Context, _, prefix string) (bool, error) {
	return m.prefixes[prefix], nil
}

func (m *prefixMemory) NextItemPublicIDForPrefix(_ context.Context, _, prefix string) (string, error) {
	m.numbers[prefix]++

	return fmt.Sprintf("%s-%d", prefix, m.numbers[prefix]), nil
}

func TestItemPrefixSharedAcrossListsAndOneOffOverride(t *testing.T) {
	repo := &prefixMemory{
		organizationMemory: &organizationMemory{
			lists: map[string]OrganizationList{
				"girdra": {ID: "girdra", OwnerID: "owner", Domain: "follow_up_list", ItemPrefix: "JWT", Version: 1},
				"jwt":    {ID: "jwt", OwnerID: "owner", Domain: "follow_up_list", ItemPrefix: "JWT", Version: 1},
				"legacy": {ID: "legacy", OwnerID: "owner", Domain: "follow_up_list", Version: 1},
			},
			items: map[string]Item{}, fields: map[string]FieldDefinition{},
		},
		prefixes: map[string]bool{"JWT": true, "HS": true, "TASK": true},
		numbers:  map[string]int{},
	}
	service := NewOrganizationService(repo, organizationTestClock{})

	ctx := context.Background()
	for _, step := range []struct {
		list, override, want string
	}{
		{"girdra", "", "JWT-1"},
		{"jwt", "", "JWT-2"},
		{"jwt", "HS", "HS-1"},
		{"legacy", "JWT", "JWT-3"},
		{"legacy", "", "TASK-1"},
	} {
		created, err := service.CreateItem(ctx, "owner", step.list, Item{
			Type: "task", Title: "Suivi", ItemPrefix: step.override,
		})
		if err != nil || created.PublicID != step.want {
			t.Fatalf("%s / %s: %+v, %v", step.list, step.override, created, err)
		}
	}

	_, err := service.CreateItem(ctx, "owner", "jwt", Item{
		Type: "task", Title: "No prefix", ItemPrefix: "UNKNOWN",
	})
	if !errors.Is(err, domain.ErrInvalid) || repo.numbers["UNKNOWN"] != 0 {
		t.Fatalf("unknown prefix allocated: %v", err)
	}
}

func TestNewListsTakeThePrefixOfTheirInstance(t *testing.T) {
	for recorded, want := range map[string]string{"": "TASK", "HS": "HS"} {
		repo := &prefixMemory{
			organizationMemory: &organizationMemory{
				lists: map[string]OrganizationList{}, items: map[string]Item{}, fields: map[string]FieldDefinition{},
			},
			defaults: ListDefaults{ItemPrefix: recorded, PriorityName: recorded},
			prefixes: map[string]bool{want: true},
			numbers:  map[string]int{},
		}
		service := NewOrganizationService(repo, organizationTestClock{})
		ctx := context.Background()

		list, err := service.CreateList(ctx, "owner", OrganizationList{Name: "Any"})
		if err != nil || list.ItemPrefix != want || list.PriorityName != recorded {
			t.Fatalf("recorded %q: list = %+v, %v", recorded, list, err)
		}

		item, err := service.CreateItem(ctx, "owner", list.ID, Item{Type: "task", Title: "Any"})
		if err != nil || item.PublicID != want+"-1" {
			t.Fatalf("recorded %q: item = %q, %v", recorded, item.PublicID, err)
		}
	}
}
