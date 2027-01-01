package portal

import (
	"context"
	"errors"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/productivity"
)

type memoryRepository struct{ values []Publication }

func (r *memoryRepository) ListPublications(context.Context, string) ([]Publication, error) {
	return append([]Publication(nil), r.values...), nil
}

func (r *memoryRepository) SavePublication(_ context.Context, _ string, value Publication) error {
	for i, current := range r.values {
		if current.Kind == value.Kind && current.ID == value.ID {
			r.values[i] = value

			return nil
		}
	}

	r.values = append(r.values, value)

	return nil
}

func (r *memoryRepository) DeletePublication(_ context.Context, _ string, kind NodeKind, id string) error {
	for i, current := range r.values {
		if current.Kind == kind && current.ID == id {
			r.values = append(r.values[:i], r.values[i+1:]...)
		}
	}

	return nil
}

type memoryCatalog struct {
	lists  map[string]productivity.OrganizationList
	items  []productivity.Item
	fields []productivity.FieldDefinition
}

func (c *memoryCatalog) ListLists(
	context.Context,
	string,
	productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	out := make([]productivity.OrganizationList, 0, len(c.lists))
	for _, list := range c.lists {
		out = append(out, list)
	}

	return out, nil
}

func (c *memoryCatalog) GetList(_ context.Context, _, id string) (productivity.OrganizationList, error) {
	list, ok := c.lists[id]
	if !ok {
		return productivity.OrganizationList{}, domain.ErrNotFound
	}

	return list, nil
}

func (c *memoryCatalog) ListItems(
	_ context.Context,
	_, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	var out []productivity.Item

	for _, item := range c.items {
		if item.ListID == listID {
			out = append(out, item)
		}
	}

	return out, nil
}

func (c *memoryCatalog) GetItem(_ context.Context, _, id string) (productivity.Item, error) {
	for _, item := range c.items {
		if item.ID == id {
			return item, nil
		}
	}

	return productivity.Item{}, domain.ErrNotFound
}

func (c *memoryCatalog) ListFields(
	context.Context,
	string,
	string,
	productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	return append([]productivity.FieldDefinition(nil), c.fields...), nil
}

func fixture() (*Service, *memoryRepository) {
	statuses := []productivity.ListStatus{
		{ID: "todo", Name: "Backlog", Group: productivity.StatusActive},
		{ID: PendingStatusID, Name: "Pending moderation", Group: productivity.StatusActive},
		{ID: "done", Name: "Done", Group: productivity.StatusDone},
	}
	catalog := &memoryCatalog{
		lists: map[string]productivity.OrganizationList{
			"l1": {ID: "l1", Name: "Roadmap", SpaceID: "s1", FolderID: "f1", Statuses: statuses},
			"l2": {ID: "l2", Name: "Internal", SpaceID: "s1", FolderID: "f2", Statuses: statuses},
			"l3": {ID: "l3", Name: "Elsewhere", SpaceID: "s2", Statuses: statuses},
		},
		items: []productivity.Item{
			{
				ID:          "i1",
				PublicID:    "GIR-1",
				ListID:      "l1",
				Type:        "Feature",
				Title:       "Public",
				Description: "secret notes",
				Status:      "Backlog",
			},
			{ID: "i2", ListID: "l1", Type: "Feature", Title: "Waiting", Status: "Pending moderation"},
			{ID: "i3", ListID: "l1", Type: "Bug", Title: "Fixed", Status: "Done"},
			{ID: "i4", ListID: "l2", Type: "Feature", Title: "Hidden list", Status: "Backlog"},
			{ID: "i5", ListID: "l3", Type: "Feature", Title: "Other space", Status: "Backlog"},
		},
	}
	repo := &memoryRepository{}

	return NewService(repo, catalog), repo
}

func TestNothingIsPublicByDefault(t *testing.T) {
	service, _ := fixture()

	lists, err := service.Lists(context.Background(), "owner")
	if err != nil || len(lists) != 0 {
		t.Fatalf("lists = %v, %v", lists, err)
	}

	if _, err = service.Items(context.Background(), "owner", "l1", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("items error = %v, want not found", err)
	}

	if _, err = service.Item(context.Background(), "owner", "i1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("item error = %v, want not found", err)
	}
}

func TestSettingIsInheritedAndTheMostPreciseLevelWins(t *testing.T) {
	service, _ := fixture()
	ctx := context.Background()

	for _, value := range []Publication{
		{Kind: KindSpace, ID: "s1", Published: true},
		{Kind: KindFolder, ID: "f2", Published: false},
	} {
		if _, err := service.Save(ctx, "owner", value); err != nil {
			t.Fatal(err)
		}
	}

	lists, err := service.Lists(ctx, "owner")
	if err != nil || len(lists) != 1 || lists[0].ID != "l1" {
		t.Fatalf("lists = %+v, %v (space published, folder f2 hidden, space s2 untouched)", lists, err)
	}

	if _, err = service.Items(ctx, "owner", "l2", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("hidden folder error = %v", err)
	}

	if _, err = service.Save(ctx, "owner", Publication{Kind: KindList, ID: "l2", Published: true}); err != nil {
		t.Fatal(err)
	}

	if items, err := service.Items(ctx, "owner", "l2", ""); err != nil || len(items) != 1 {
		t.Fatalf("list setting must win over its hidden folder: %v, %v", items, err)
	}
}

func TestProjectionHidesWhatIsNotPublished(t *testing.T) {
	service, _ := fixture()
	ctx := context.Background()

	if _, err := service.Save(
		ctx,
		"owner",
		Publication{Kind: KindList, ID: "l1", Published: true, ItemTypes: []string{"Feature", "Bug"}},
	); err != nil {
		t.Fatal(err)
	}

	items, err := service.Items(ctx, "owner", "l1", "")
	if err != nil {
		t.Fatal(err)
	}

	titles := map[string]bool{}
	for _, item := range items {
		titles[item.Title] = true

		if item.Description != "" {
			t.Fatalf("description exposed without ShowDescription: %+v", item)
		}
	}

	if !titles["Public"] || !titles["Fixed"] || titles["Waiting"] {
		t.Fatalf("titles = %v: the pending item must never be public", titles)
	}

	if _, err = service.Item(ctx, "owner", "i2"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("pending item error = %v, want not found", err)
	}

	if _, err = service.Item(ctx, "owner", "i4"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("item of an unpublished list error = %v, want not found", err)
	}
}

func TestStatusAndTypeFiltersAndDescription(t *testing.T) {
	service, _ := fixture()
	ctx := context.Background()

	if _, err := service.Save(ctx, "owner", Publication{
		Kind:            KindList,
		ID:              "l1",
		Published:       true,
		StatusIDs:       []string{"todo"},
		ItemTypes:       []string{"Feature"},
		ShowDescription: true,
	}); err != nil {
		t.Fatal(err)
	}

	items, err := service.Items(ctx, "owner", "l1", "")
	if err != nil || len(items) != 1 || items[0].Title != "Public" || items[0].Description != "secret notes" {
		t.Fatalf("items = %+v, %v", items, err)
	}

	byStatus, err := service.Items(ctx, "owner", "l1", "done")
	if err != nil || len(byStatus) != 0 {
		t.Fatalf("a status outside the setting must stay empty: %+v, %v", byStatus, err)
	}

	lists, _ := service.Lists(ctx, "owner")
	if len(lists) != 1 || len(lists[0].Statuses) != 1 || lists[0].Statuses[0].ID != "todo" {
		t.Fatalf("published statuses = %+v", lists)
	}
}

func TestSaveRefusesInvalidSettings(t *testing.T) {
	service, _ := fixture()
	ctx := context.Background()

	cases := map[string]Publication{
		"kind":    {Kind: "portal", ID: "s1", Published: true},
		"node":    {Kind: KindSpace, ID: "bad id!", Published: true},
		"list":    {Kind: KindList, ID: "missing", Published: true},
		"pending": {Kind: KindList, ID: "l1", Published: true, StatusIDs: []string{PendingStatusID}},
	}

	for name, value := range cases {
		if _, err := service.Save(ctx, "owner", value); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: error = %v, want invalid", name, err)
		}
	}
}

func TestRemoveMakesTheNodeInheritAgain(t *testing.T) {
	service, repo := fixture()
	ctx := context.Background()

	_, _ = service.Save(ctx, "owner", Publication{Kind: KindList, ID: "l1", Published: true})

	if err := service.Remove(ctx, "owner", KindList, "l1"); err != nil || len(repo.values) != 0 {
		t.Fatalf("remove = %v, left %v", err, repo.values)
	}

	if _, err := service.Items(ctx, "owner", "l1", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("error after remove = %v", err)
	}
}
