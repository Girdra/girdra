package mongo

import (
	"context"
	"reflect"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/productivity"
)

func TestProductivitySourceResolverBatchMatchesSingleResolution(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repository := NewProductivityRepository(db)

	owner, listID := "source-batch-owner", "source-batch-list"
	if err := repository.CreateOrganizationList(ctx, productivity.OrganizationList{
		ID: listID, OwnerID: owner, Name: "Sources", Domain: "tasks",
		Visibility: productivity.VisibilityPrivate, SpaceID: "source-batch-workspace",
		Version: 1,
	}); err != nil {
		t.Fatalf("create source list: %v", err)
	}

	now := time.Now().UTC()

	items := []productivity.Item{
		{ID: "source-one", OwnerID: owner, ListID: listID, Type: "task", Title: "Un", Status: "todo", Version: 1},
		{ID: "source-two", OwnerID: owner, ListID: listID, Type: "task", Title: "Deux", Status: "doing", Version: 1},
	}
	for _, item := range items {
		item.CreatedAt, item.UpdatedAt = now, now
		if err := repository.CreateItem(ctx, item); err != nil {
			t.Fatalf("create source item %s: %v", item.ID, err)
		}
	}

	resolver := &ProductivitySourceResolver{db: db}
	refs := []productivity.ResourceRef{
		{Domain: "item", ID: "source-one"},
		{Domain: "item", ID: "missing"},
		{Domain: "item", ID: "source-two"},
	}

	batched, err := resolver.ResolveSources(ctx, owner, refs)
	if err != nil {
		t.Fatalf("resolve batch: %v", err)
	}

	if len(batched) != len(refs) {
		t.Fatalf("batch results = %d, want %d", len(batched), len(refs))
	}

	for index, ref := range refs {
		single, singleErr := resolver.ResolveSource(ctx, owner, ref)
		if singleErr != nil {
			t.Fatalf("resolve single %q: %v", ref.ID, singleErr)
		}

		if !reflect.DeepEqual(batched[index], single) {
			t.Errorf("batch result %q = %+v, single = %+v", ref.ID, batched[index], single)
		}
	}

	wrongOwner, err := resolver.ResolveSources(context.Background(), "different-owner", refs[:1])
	if err != nil {
		t.Fatalf("resolve under another owner: %v", err)
	}

	if len(wrongOwner) != 1 || wrongOwner[0].Available {
		t.Fatalf("owner-scoped batch result = %+v, want unavailable", wrongOwner)
	}
}
