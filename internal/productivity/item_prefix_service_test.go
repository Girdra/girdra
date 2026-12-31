package productivity

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"girdra.dev/girdra/internal/domain"
)

type prefixMemory struct {
	*organizationMemory
	prefixes map[string]bool
	numbers  map[string]int
}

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
		prefixes: map[string]bool{"JWT": true},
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
	} {
		created, err := service.CreateItem(ctx, "owner", step.list, Item{
			Type: "task", Title: "Suivi", ItemPrefix: step.override,
		})
		if err != nil || created.PublicID != step.want {
			t.Fatalf("%s / %s: %+v, %v", step.list, step.override, created, err)
		}
	}

	_, err := service.CreateItem(ctx, "owner", "jwt", Item{
		Type: "task", Title: "Sans préfixe", ItemPrefix: "UNKNOWN",
	})
	if !errors.Is(err, domain.ErrInvalid) || repo.numbers["UNKNOWN"] != 0 {
		t.Fatalf("unknown prefix allocated: %v", err)
	}
}
