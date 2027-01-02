package portal

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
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

func (c *memoryCatalog) GetItemByPublicID(_ context.Context, _, publicID string) (productivity.Item, error) {
	for _, item := range c.items {
		if item.PublicID == publicID && publicID != "" {
			return item, nil
		}
	}

	return productivity.Item{}, domain.ErrNotFound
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
			{ID: "i3", PublicID: "TASK-7", ListID: "l1", Type: "Bug", Title: "Fixed", Status: "Done"},
			{ID: "i4", ListID: "l2", Type: "Feature", Title: "Hidden list", Status: "Backlog"},
			{ID: "i5", ListID: "l3", Type: "Feature", Title: "Other space", Status: "Backlog"},
		},
	}
	repo := &memoryRepository{}

	return NewService(repo, &memoryHosts{}, catalog), repo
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

func TestProjectionKeepsTheItemsOfTheChosenPrefixes(t *testing.T) {
	service, _ := fixture()
	ctx := context.Background()

	if _, err := service.Save(
		ctx,
		"owner",
		Publication{Kind: KindList, ID: "l1", Published: true, ItemPrefixes: []string{"TASK", " TASK ", ""}},
	); err != nil {
		t.Fatal(err)
	}

	items, err := service.Items(ctx, "owner", "l1", "")
	if err != nil {
		t.Fatal(err)
	}

	if len(items) != 1 || items[0].Title != "Fixed" {
		t.Fatalf("items = %+v, want only the TASK item", items)
	}

	if _, err := service.Save(
		ctx,
		"owner",
		Publication{Kind: KindList, ID: "l1", Published: true, ItemPrefixes: []string{"not a prefix"}},
	); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("err = %v, want an invalid prefix", err)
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

type memoryHosts struct{ values []Host }

func (r *memoryHosts) ListHosts(context.Context, string) ([]Host, error) { return r.values, nil }

func (r *memoryHosts) ListAllHosts(context.Context) ([]string, error) {
	names := make([]string, 0, len(r.values))
	for _, host := range r.values {
		names = append(names, host.Name)
	}

	return names, nil
}

func (r *memoryHosts) AddHost(_ context.Context, _ string, host Host) error {
	for _, current := range r.values {
		if current.Name == host.Name {
			return domain.ErrConflict
		}
	}

	r.values = append(r.values, host)

	return nil
}

func (r *memoryHosts) RemoveHost(_ context.Context, _, name string) error {
	for i, current := range r.values {
		if current.Name == name {
			r.values = append(r.values[:i], r.values[i+1:]...)
		}
	}

	return nil
}

func TestNormalizeHost(t *testing.T) {
	good := map[string]string{
		"Community.Example.com": "community.example.com",
		"Portal.Example.org.":   "portal.example.org",
		"a-b.example.com":       "a-b.example.com",
	}

	for input, want := range good {
		if got, err := NormalizeHost(input); err != nil || got != want {
			t.Errorf("NormalizeHost(%q) = %q, %v; want %q", input, got, err, want)
		}
	}

	for _, input := range []string{
		"", "localhost", "https://example.com", "example.com:8080", "example.com/path", "user@example.com",
		"192.168.1.10", "[::1]", "-bad.example.com", "bad_.example.com", "ex ample.com", strings.Repeat("a", 64) + ".com",
	} {
		if got, err := NormalizeHost(input); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("NormalizeHost(%q) = %q, %v; want invalid", input, got, err)
		}
	}
}

func TestHostsAreUniqueAndResolvedFromTheHostHeader(t *testing.T) {
	service, _ := fixture()
	ctx := context.Background()

	if service.IsPortalHost(ctx, "community.example.com") {
		t.Fatal("no host is registered yet")
	}

	if _, err := service.AddHost(ctx, "owner", "Community.Example.com"); err != nil {
		t.Fatal(err)
	}

	if _, err := service.AddHost(ctx, "other", "community.example.com"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate error = %v, want conflict", err)
	}

	for header, want := range map[string]bool{
		"community.example.com":      true,
		"COMMUNITY.example.com:8443": true,
		"example.com":                false,
		"other.example.com":          false,
		"":                           false,
		"[::1]:8080":                 false,
	} {
		if got := service.IsPortalHost(ctx, header); got != want {
			t.Errorf("IsPortalHost(%q) = %v, want %v", header, got, want)
		}
	}

	if err := service.RemoveHost(ctx, "owner", "community.example.com"); err != nil {
		t.Fatal(err)
	}

	if service.IsPortalHost(ctx, "community.example.com") {
		t.Fatal("a removed host must stop serving the portal at once")
	}
}

func closedFixture() (*Service, *memoryCatalog) {
	service, _ := fixture()

	catalog, ok := service.catalog.(*memoryCatalog)
	if !ok {
		panic("the fixture uses a memory catalog")
	}

	list := catalog.lists["l1"]
	list.Statuses = append(list.Statuses, productivity.ListStatus{
		ID: "archived", Name: "Archived", Group: productivity.StatusClosed,
	})
	catalog.lists["l1"] = list
	catalog.items = append(catalog.items, productivity.Item{
		ID: "i6", ListID: "l1", Type: "Feature", Title: "Old", Status: "Archived",
	})

	return service, catalog
}

func TestClosedStatusesAreHiddenUnlessTheSettingAsksForThem(t *testing.T) {
	service, _ := closedFixture()
	ctx := context.Background()

	if _, err := service.Save(ctx, "owner", Publication{Kind: KindList, ID: "l1", Published: true}); err != nil {
		t.Fatal(err)
	}

	items, _ := service.Items(ctx, "owner", "l1", "")
	for _, item := range items {
		if item.Title == "Old" {
			t.Fatalf("a closed status must be hidden by default: %+v", items)
		}
	}

	lists, _ := service.Lists(ctx, "owner")
	for _, status := range lists[0].Statuses {
		if status.ID == "archived" {
			t.Fatalf("the closed status is listed: %+v", lists[0].Statuses)
		}
	}

	if _, err := service.Save(
		ctx, "owner", Publication{Kind: KindList, ID: "l1", Published: true, ShowClosed: true},
	); err != nil {
		t.Fatal(err)
	}

	items, _ = service.Items(ctx, "owner", "l1", "")
	if !slices.ContainsFunc(items, func(item PublicItem) bool { return item.Title == "Old" }) {
		t.Fatalf("ShowClosed must publish the closed statuses: %+v", items)
	}
}

func TestItemsArePagedWithAnOpaqueCursor(t *testing.T) {
	service, catalog := closedFixture()
	ctx := context.Background()

	for i := range 5 {
		catalog.items = append(catalog.items, productivity.Item{
			ID: "p" + strconv.Itoa(i), ListID: "l1", Type: "Feature", Title: "P" + strconv.Itoa(i), Status: "Backlog",
		})
	}

	if _, err := service.Save(ctx, "owner", Publication{Kind: KindList, ID: "l1", Published: true}); err != nil {
		t.Fatal(err)
	}

	first, err := service.ItemsPage(ctx, "owner", "l1", "", 3, "")
	if err != nil || len(first.Items) != 3 || first.NextCursor == "" || first.Total != 7 {
		t.Fatalf("first page = %+v, %v", first, err)
	}

	second, err := service.ItemsPage(ctx, "owner", "l1", "", 3, first.NextCursor)
	if err != nil || len(second.Items) != 3 || second.Items[0].ID == first.Items[0].ID {
		t.Fatalf("second page = %+v, %v", second, err)
	}

	last, err := service.ItemsPage(ctx, "owner", "l1", "", 3, second.NextCursor)
	if err != nil || len(last.Items) != 1 || last.NextCursor != "" {
		t.Fatalf("last page = %+v, %v", last, err)
	}

	if _, err = service.ItemsPage(ctx, "owner", "l1", "", 3, "nope"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("bad cursor error = %v, want invalid", err)
	}

	if _, err = service.ItemsPage(ctx, "owner", "l2", "", 3, ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unpublished list error = %v, want not found", err)
	}
}

func TestTheActiveFilterKeepsTheStatusesOfTheActiveGroup(t *testing.T) {
	service, _ := closedFixture()
	ctx := context.Background()

	if _, err := service.Save(ctx, "owner", Publication{
		Kind: KindList, ID: "l1", Published: true, ShowClosed: true,
	}); err != nil {
		t.Fatal(err)
	}

	everything, err := service.Items(ctx, "owner", "l1", "")
	if err != nil {
		t.Fatal(err)
	}

	active, err := service.Items(ctx, "owner", "l1", ActiveStatuses)
	if err != nil || len(active) == 0 || len(active) >= len(everything) {
		t.Fatalf("active = %d of %d items, %v: the closed ones must be left out", len(active), len(everything), err)
	}

	for _, item := range active {
		if item.Status.Group != string(productivity.StatusActive) {
			t.Fatalf("%+v is not in the active group", item)
		}
	}
}
