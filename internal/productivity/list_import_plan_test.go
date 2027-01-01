package productivity

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

func TestPlanImportedItemsOrdersParentsWithoutChangingSource(t *testing.T) {
	items := []Item{
		{ID: "child", ListID: "list", PublicID: "HS-8", ParentID: "parent", Order: 3},
		{ID: "other", ListID: "list", PublicID: "HS-3", Order: 1},
		{ID: "parent", ListID: "list", PublicID: "HS-2", Order: 2},
	}
	original := append([]Item(nil), items...)

	plan, err := PlanImportedItems("list", items, 0)
	if err != nil {
		t.Fatal(err)
	}

	got := []string{plan[0].ID, plan[1].ID, plan[2].ID}
	if !reflect.DeepEqual(got, []string{"parent", "child", "other"}) {
		t.Fatalf("order = %v", got)
	}

	if !reflect.DeepEqual(items, original) || plan[1].ParentID != "parent" || plan[1].Order != 3 {
		t.Fatalf("planning changed source data: %+v", items)
	}
}

func TestPlanImportedItemsRejectsInvalidIdentitiesAndHierarchies(t *testing.T) {
	item := func(id, publicID, parent string) Item {
		return Item{ID: id, ListID: "list", PublicID: publicID, ParentID: parent}
	}

	tests := []struct {
		name  string
		items []Item
		depth int
	}{
		{"duplicate source ID", []Item{item("a", "HS-1", ""), item("a", "HS-2", "")}, 0},
		{"duplicate public ID", []Item{item("a", "HS-1", ""), item("b", "HS-1", "")}, 0},
		{"invalid public ID", []Item{item("a", "hs-1", "")}, 0},
		{"missing parent", []Item{item("a", "HS-1", "missing")}, 0},
		{"self parent", []Item{item("a", "HS-1", "a")}, 0},
		{"cycle", []Item{item("a", "HS-1", "b"), item("b", "HS-2", "a")}, 0},
		{"other list", []Item{{ID: "a", ListID: "other", PublicID: "HS-1"}}, 0},
		{"depth limit", []Item{item("a", "HS-1", ""), item("b", "HS-2", "a"), item("c", "HS-3", "b")}, 1},
		{"invalid depth limit", nil, maxItemHierarchyDepth + 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := PlanImportedItems("list", test.items, test.depth); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("error = %v, want invalid", err)
			}
		})
	}
}

func TestPlanImportedItemsEnforcesTheMaximumDepth(t *testing.T) {
	items := make([]Item, maxItemHierarchyDepth+2)

	parent := ""
	for index := range items {
		items[index] = Item{
			ID: fmt.Sprint(index), ListID: "list",
			PublicID: fmt.Sprintf("HS-%d", index+1), ParentID: parent,
		}
		parent = items[index].ID
	}

	if _, err := PlanImportedItems("list", items[:maxItemHierarchyDepth+1], 0); err != nil {
		t.Fatalf("maximum depth rejected: %v", err)
	}

	if _, err := PlanImportedItems("list", items, 0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("excessive depth error = %v, want invalid", err)
	}
}
