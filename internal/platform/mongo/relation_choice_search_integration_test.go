package mongo

// French item titles are intentional: relation-choice search must handle accented text.

import (
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
)

func TestRelationChoiceSearchMongoFindsFrenchTextAndIsOwnerScopedActiveAndLimited(t *testing.T) {
	db, ctx, cleanup := financialIntegrationDatabaseForTest(t)
	defer cleanup()

	repo := NewProductivityRepository(db)

	archivedAt := time.Now().UTC()
	for _, list := range []organizationListDTO{
		{ID: "active", OwnerID: "owner-a"},
		{ID: "active-second", OwnerID: "owner-a"},
		{ID: "archived", OwnerID: "owner-a", ArchivedAt: &archivedAt},
		{ID: "foreign", OwnerID: "owner-b"},
	} {
		if _, err := db.DB.Collection("organization_lists").InsertOne(ctx, list); err != nil {
			t.Fatal(err)
		}
	}

	items := make([]any, 0, 54)

	items = append(
		items,
		itemDTO(
			productivity.Item{
				ID:      "archived-list",
				OwnerID: "owner-a",
				ListID:  "archived",
				Title:   "Chaudière",
				Type:    "task",
				Version: 1,
			},
		),
		itemDTO(
			productivity.Item{
				ID:      "foreign-list",
				OwnerID: "owner-b",
				ListID:  "foreign",
				Title:   "Chaudière",
				Type:    "task",
				Version: 1,
			},
		),
		itemDTO(
			productivity.Item{
				ID:         "archived-item",
				OwnerID:    "owner-a",
				ListID:     "active",
				Title:      "Chaudière",
				Type:       "task",
				Version:    1,
				ArchivedAt: &archivedAt,
			},
		),
	)
	for i := range 25 {
		items = append(items, itemDTO(productivity.Item{
			ID: "match-" + time.Unix(int64(i), 0).Format("150405"), OwnerID: "owner-a",
			ListID: "active", Title: "Chaudière principale", Type: "task", Version: 1,
		}))
	}

	for i := range 26 {
		items = append(items, itemDTO(productivity.Item{
			ID: "match-second-" + time.Unix(int64(i), 0).Format("150405"), OwnerID: "owner-a",
			ListID: "active-second", Title: "Chaudière secondaire", Type: "task", Version: 1,
		}))
	}

	if _, err := db.DB.Collection("organization_items").InsertMany(ctx, items); err != nil {
		t.Fatal(err)
	}

	all, err := repo.SearchRelationChoiceItems(ctx, "owner-a", "chaudière", 100)
	if err != nil {
		t.Fatal(err)
	}

	if len(all) != 51 {
		t.Fatalf("all active-list choices = %d, want 51", len(all))
	}

	listCounts := map[string]int{}
	seen := map[string]bool{}

	for _, item := range all {
		if item.OwnerID != "owner-a" ||
			(item.ListID != "active" && item.ListID != "active-second") ||
			item.IsArchived() {
			t.Fatalf("inaccessible item in relation choices: %+v", item)
		}

		if seen[item.ID] {
			t.Fatalf("duplicate relation choice %q", item.ID)
		}

		seen[item.ID] = true
		listCounts[item.ListID]++
	}

	if listCounts["active"] != 25 || listCounts["active-second"] != 26 {
		t.Fatalf("choices did not span both active lists: %+v", listCounts)
	}

	got, err := repo.SearchRelationChoiceItems(ctx, "owner-a", "chaudière", 50)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 50 {
		t.Fatalf("got %d choices, want 50", len(got))
	}

	seen = map[string]bool{}

	for _, item := range got {
		if item.OwnerID != "owner-a" ||
			(item.ListID != "active" && item.ListID != "active-second") ||
			item.IsArchived() {
			t.Fatalf("inaccessible item in relation choices: %+v", item)
		}

		if seen[item.ID] {
			t.Fatalf("duplicate limited choice %q", item.ID)
		}

		seen[item.ID] = true
	}

	literal, err := repo.SearchRelationChoiceItems(ctx, "owner-a", "chaudière.", 50)
	if err != nil {
		t.Fatal(err)
	}

	if len(literal) != 0 {
		t.Fatalf("regex metacharacter was not treated literally: %+v", literal)
	}
}
