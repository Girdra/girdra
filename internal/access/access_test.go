package access_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/ownerscope"
	"go.girdra.dev/girdra/internal/productivity"
)

const owner = "owner@example.com"

type grants struct {
	mu     sync.Mutex
	values map[string]access.Grant
}

func newGrants() *grants { return &grants{values: map[string]access.Grant{}} }

func (r *grants) Create(_ context.Context, value access.Grant) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.values[value.ID] = value

	return nil
}

func (r *grants) Get(_ context.Context, ownerID, id string) (access.Grant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.values[id]
	if !ok || value.OwnerID != ownerID {
		return access.Grant{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *grants) Find(
	_ context.Context,
	ownerID, memberID string,
	level access.Level,
	resourceID string,
) (access.Grant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, value := range r.values {
		if value.OwnerID == ownerID && value.MemberID == memberID && value.Level == level &&
			value.ResourceID == resourceID {
			return value, nil
		}
	}

	return access.Grant{}, domain.ErrNotFound
}

func (r *grants) filter(match func(access.Grant) bool) []access.Grant {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := []access.Grant{}

	for _, value := range r.values {
		if !value.IsArchived() && match(value) {
			result = append(result, value)
		}
	}

	return result
}

func (r *grants) ListByMember(_ context.Context, ownerID, memberID string) ([]access.Grant, error) {
	return r.filter(func(value access.Grant) bool {
		return value.OwnerID == ownerID && value.MemberID == memberID
	}), nil
}

func (r *grants) ListByResource(
	_ context.Context,
	ownerID string,
	level access.Level,
	resourceID string,
) ([]access.Grant, error) {
	return r.filter(func(value access.Grant) bool {
		return value.OwnerID == ownerID && value.Level == level && value.ResourceID == resourceID
	}), nil
}

func (r *grants) Update(_ context.Context, value access.Grant, expected uint64) (access.Grant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	current, ok := r.values[value.ID]
	if !ok || current.Version != expected {
		return access.Grant{}, domain.ErrConflict
	}

	value.Version = expected + 1
	r.values[value.ID] = value

	return value, nil
}

type members map[string]household.Member

func (m members) Get(_ context.Context, id string) (household.Member, error) {
	value, ok := m[id]
	if !ok {
		return household.Member{}, domain.ErrNotFound
	}

	return value, nil
}

// The hierarchy is “Home” › “Work” › “Project”, with “Shopping” directly in “Home” and a separate “Office” space for “Taxes”.
type hierarchy struct{}

var (
	spaces  = []productivity.Space{{ID: "maison", Name: "Home"}, {ID: "bureau", Name: "Office"}}
	folders = []productivity.Folder{{ID: "travaux", SpaceID: "maison", Name: "Work"}}
	lists   = []productivity.OrganizationList{
		{ID: "chantier", SpaceID: "maison", FolderID: "travaux", Name: "Project"},
		{ID: "courses", SpaceID: "maison", Name: "Shopping"},
		{ID: "impots", SpaceID: "bureau", Name: "Taxes"},
	}
	amount = int64(1200)
	items  = []productivity.Item{
		{ID: "cuisine", ListID: "chantier", Title: "Cuisine", Description: "Plan complet"},
		{ID: "plan", ListID: "chantier", ParentID: "cuisine", Title: "Plan de travail"},
		{
			ID: "devis", ListID: "chantier", ParentID: "plan", Title: "Devis",
			Fields: map[string]productivity.CustomValue{
				"prix":  {Type: productivity.FieldAmount, Amount: &amount},
				"notes": {Type: productivity.FieldText, Text: "ok"},
			},
		},
		{ID: "salon", ListID: "chantier", Title: "Salon"},
	}
)

func (hierarchy) GetSpace(_ context.Context, _, id string) (productivity.Space, error) {
	for _, value := range spaces {
		if value.ID == id {
			return value, nil
		}
	}

	return productivity.Space{}, domain.ErrNotFound
}

func (hierarchy) GetFolder(_ context.Context, _, id string) (productivity.Folder, error) {
	for _, value := range folders {
		if value.ID == id {
			return value, nil
		}
	}

	return productivity.Folder{}, domain.ErrNotFound
}

func (hierarchy) GetList(_ context.Context, _, id string) (productivity.OrganizationList, error) {
	for _, value := range lists {
		if value.ID == id {
			return value, nil
		}
	}

	return productivity.OrganizationList{}, domain.ErrNotFound
}

func (hierarchy) GetItem(_ context.Context, _, id string) (productivity.Item, error) {
	for _, value := range items {
		if value.ID == id {
			return value, nil
		}
	}

	return productivity.Item{}, domain.ErrNotFound
}

func (hierarchy) ListFolders(
	context.Context,
	string,
	productivity.OrganizationFilter,
) ([]productivity.Folder, error) {
	return folders, nil
}

func (hierarchy) ListLists(
	context.Context,
	string,
	productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	return lists, nil
}

func (hierarchy) ListItems(
	_ context.Context,
	_, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	result := []productivity.Item{}

	for _, value := range items {
		if value.ListID == listID {
			result = append(result, value)
		}
	}

	return result, nil
}

var household3 = members{
	"camille": {ID: "camille", OwnerID: owner, Email: "camille@example.com", Role: actor.RoleMember},
	"lea":     {ID: "lea", OwnerID: owner, Email: "lea@example.com", Role: actor.RoleReader},
	"admin":   {ID: "admin", OwnerID: owner, Email: "admin@example.com", Role: actor.RoleAdmin},
}

func asOwner() context.Context {
	return actor.With(ownerscope.WithOwner(context.Background(), owner), actor.Owner(owner, "Alex", ""))
}

func as(id string) context.Context {
	return actor.With(ownerscope.WithOwner(context.Background(), owner), household3[id].Actor())
}

func newService() (*access.Service, *grants) {
	repository := newGrants()

	return access.NewService(repository, household3, hierarchy{}), repository
}

func share(t *testing.T, service *access.Service, member string, level access.Level, id string, p access.Permission) {
	t.Helper()

	if _, err := service.Share(asOwner(), access.GrantInput{
		MemberID: member, Level: level, ResourceID: id, Permission: p,
	}); err != nil {
		t.Fatal(err)
	}
}

func scopeOf(t *testing.T, service *access.Service, member string) *access.Scope {
	t.Helper()

	scope, err := service.ScopeFor(as(member))
	if err != nil {
		t.Fatal(err)
	}

	return scope
}

func item(id string) productivity.Item {
	value, _ := hierarchy{}.GetItem(context.Background(), owner, id)

	return value
}

func TestSpaceGrantOpensEverythingBelow(t *testing.T) {
	service, _ := newService()
	share(t, service, "camille", access.LevelSpace, "maison", access.PermissionEdit)

	scope := scopeOf(t, service, "camille")
	if !scope.SpaceVisible("maison") || scope.SpaceVisible("bureau") || !scope.FolderVisible("travaux") {
		t.Fatal("the space and its folder should show, not the other space")
	}

	if scope.ListPermission("chantier") != access.PermissionEdit ||
		scope.ListPermission("courses") != access.PermissionEdit || scope.ListVisible("impots") {
		t.Fatal("every list of the space, and only those, should be open")
	}

	if scope.ItemPermission(item("devis")) != access.PermissionEdit {
		t.Fatal("items of a shared space are editable")
	}
}

func TestListGrantShowsItsPathButNotItsSiblings(t *testing.T) {
	service, _ := newService()
	share(t, service, "camille", access.LevelList, "courses", access.PermissionRead)

	scope := scopeOf(t, service, "camille")
	if !scope.SpaceVisible("maison") || scope.FolderVisible("travaux") || scope.ListVisible("chantier") {
		t.Fatal("only the space leading to the list should show")
	}

	if scope.ListPermission("courses") != access.PermissionRead {
		t.Fatalf("list permission = %q", scope.ListPermission("courses"))
	}

	if scope.CanCreateIn("courses", nil) {
		t.Fatal("a read share must not allow adding items")
	}
}

func TestItemGrantOpensSubItemsAndShowsParentsAsPath(t *testing.T) {
	service, _ := newService()
	share(t, service, "camille", access.LevelItem, "plan", access.PermissionEdit)

	scope := scopeOf(t, service, "camille")
	if !scope.ListVisible("chantier") || scope.ListPermission("chantier") != access.PermissionNone {
		t.Fatal("the list should show as a path only")
	}

	if !scope.FolderVisible("travaux") || !scope.SpaceVisible("maison") {
		t.Fatal("the folder and space leading to the item should show")
	}

	if scope.ItemPermission(item("plan")) != access.PermissionEdit ||
		scope.ItemPermission(item("devis")) != access.PermissionEdit {
		t.Fatal("the item and its sub-items should be editable")
	}

	if !scope.IsPath(item("cuisine")) || scope.ItemVisible(item("salon")) {
		t.Fatal("the parent is a path row and the sibling is hidden")
	}

	parent := item("plan")
	if !scope.CanCreateIn("chantier", &parent) || scope.CanCreateIn("chantier", nil) {
		t.Fatal("a member adds sub-items under the shared item only")
	}

	visible := scope.FilterItems(items)
	if len(visible) != 3 {
		t.Fatalf("visible = %+v", visible)
	}

	if visible[0].ID != "cuisine" || visible[0].Description != "" {
		t.Fatalf("the path row must lose its content: %+v", visible[0])
	}
}

func TestReaderIsCappedToRead(t *testing.T) {
	service, repository := newService()

	if _, err := service.Share(asOwner(), access.GrantInput{
		MemberID: "lea", Level: access.LevelList, ResourceID: "courses", Permission: access.PermissionEdit,
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("a reader cannot be given edit: %v", err)
	}

	// A grant stored before the member became a reader stays read-only.
	_ = repository.Create(context.Background(), access.Grant{
		ID: "old", OwnerID: owner, MemberID: "lea", Level: access.LevelList, ResourceID: "courses",
		Permission: access.PermissionEdit, Version: 1,
	})

	if scopeOf(t, service, "lea").ListPermission("courses") != access.PermissionRead {
		t.Fatal("a reader only reads")
	}
}

func TestShareRules(t *testing.T) {
	service, _ := newService()

	if _, err := service.Share(as("camille"), access.GrantInput{
		MemberID: "camille", Level: access.LevelList, ResourceID: "courses", Permission: access.PermissionRead,
	}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("a member cannot share: %v", err)
	}

	if _, err := service.Share(asOwner(), access.GrantInput{
		MemberID: "admin", Level: access.LevelList, ResourceID: "courses", Permission: access.PermissionRead,
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("an administrator needs no share: %v", err)
	}

	if _, err := service.Share(asOwner(), access.GrantInput{
		MemberID: "camille", Level: access.LevelList, ResourceID: "nope", Permission: access.PermissionRead,
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown resource: %v", err)
	}

	first, err := service.Share(asOwner(), access.GrantInput{
		MemberID: "camille", Level: access.LevelList, ResourceID: "courses", Permission: access.PermissionRead,
	})
	if err != nil {
		t.Fatal(err)
	}

	again, err := service.Share(asOwner(), access.GrantInput{
		MemberID: "camille", Level: access.LevelList, ResourceID: "courses", Permission: access.PermissionEdit,
	})
	if err != nil || again.ID != first.ID || again.Permission != access.PermissionEdit {
		t.Fatalf("sharing again changes the grant: %+v %v", again, err)
	}

	revoked, err := service.Revoke(asOwner(), again.ID, again.Version)
	if err != nil || !revoked.IsArchived() {
		t.Fatalf("revoke: %+v %v", revoked, err)
	}

	if scopeOf(t, service, "camille").ListVisible("courses") {
		t.Fatal("a revoked share closes the list at once")
	}
}

func TestListForResourceShowsInheritedGrants(t *testing.T) {
	service, _ := newService()
	share(t, service, "camille", access.LevelSpace, "maison", access.PermissionRead)
	share(t, service, "lea", access.LevelItem, "plan", access.PermissionRead)

	entries, err := service.ListForResource(asOwner(), access.LevelItem, "devis")
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}

	for _, entry := range entries {
		if !entry.Inherited || entry.SourceName == "" {
			t.Fatalf("entry = %+v", entry)
		}
	}

	if _, err = service.ListForResource(
		as("camille"),
		access.LevelList,
		"courses",
	); !errors.Is(
		err,
		domain.ErrForbidden,
	) {
		t.Fatalf("a member cannot read shares: %v", err)
	}
}

func TestAdministratorsSeeEverything(t *testing.T) {
	service, _ := newService()

	scope := scopeOf(t, service, "admin")
	if !scope.Full() || !scope.ListVisible("impots") {
		t.Fatal("an administrator sees the whole household")
	}
}

type views map[string]productivity.SavedView

func (v views) GetView(_ context.Context, _, id string) (productivity.SavedView, error) {
	if value, ok := v[id]; ok {
		return value, nil
	}

	return productivity.SavedView{}, domain.ErrNotFound
}

var savedViews = views{
	// « Devis » shows only the items whose title contains « devis ».
	"devis-view": {
		ID:       "devis-view",
		Name:     "Devis",
		Location: &productivity.ViewLocation{Level: productivity.ViewLocationList, ID: "chantier"},
		Configuration: &productivity.ViewConfiguration{
			Kind: productivity.ViewList, ListIDs: []string{"chantier"},
			Filters: []productivity.ViewFilter{{Field: "title", Operator: "contains", Values: []string{"devis"}}},
		},
	},
	"chantier-board": {
		ID:            "chantier-board",
		Name:          "Board",
		Location:      &productivity.ViewLocation{Level: productivity.ViewLocationList, ID: "chantier"},
		Configuration: &productivity.ViewConfiguration{Kind: productivity.ViewBoard, ListIDs: []string{"chantier"}},
	},
	"courses-list": {
		ID:            "courses-list",
		Name:          "Liste",
		Location:      &productivity.ViewLocation{Level: productivity.ViewLocationList, ID: "courses"},
		Configuration: &productivity.ViewConfiguration{Kind: productivity.ViewList, ListIDs: []string{"courses"}},
	},
	"model": {
		ID: "model", Name: "Template", Location: &productivity.ViewLocation{Level: productivity.ViewLocationTemplate},
		Configuration: &productivity.ViewConfiguration{Kind: productivity.ViewList},
	},
}

func TestViewGrantShowsThatViewAndItsItemsOnly(t *testing.T) {
	service, _ := newService()
	service.WithViews(savedViews)
	share(t, service, "camille", access.LevelView, "devis-view", access.PermissionRead)

	scope := scopeOf(t, service, "camille")
	if !scope.ListVisible("chantier") || scope.ListPermission("chantier") != access.PermissionNone ||
		!scope.ViewsOnly("chantier") {
		t.Fatal("the list should show through its shared view only")
	}

	if !scope.ViewVisible(savedViews["devis-view"]) || scope.ViewVisible(savedViews["chantier-board"]) ||
		scope.ViewVisible(savedViews["courses-list"]) {
		t.Fatal("only the shared view should show")
	}

	if scope.ItemPermission(item("devis")) != access.PermissionRead {
		t.Fatal("the item shown by the view should be readable")
	}

	if !scope.IsPath(item("plan")) || !scope.IsPath(item("cuisine")) || scope.ItemVisible(item("salon")) {
		t.Fatal("the parents of a shown item are path rows, other items stay hidden")
	}

	if scope.CanCreateIn("chantier", nil) {
		t.Fatal("a view share must not allow adding items at the top of the list")
	}
}

func TestListGrantShowsEveryViewOfTheList(t *testing.T) {
	service, _ := newService()
	service.WithViews(savedViews)
	share(t, service, "camille", access.LevelView, "devis-view", access.PermissionRead)
	share(t, service, "camille", access.LevelList, "chantier", access.PermissionRead)

	scope := scopeOf(t, service, "camille")
	if scope.ViewsOnly("chantier") || !scope.ViewVisible(savedViews["chantier-board"]) ||
		scope.ViewVisible(savedViews["model"]) {
		t.Fatal("a list share opens all its views, never the view models")
	}

	if !scope.ItemVisible(item("salon")) {
		t.Fatal("a list share opens all its items")
	}
}

func TestOnlyListViewsCanBeShared(t *testing.T) {
	service, _ := newService()

	if _, err := service.Share(asOwner(), access.GrantInput{
		MemberID: "camille", Level: access.LevelView, ResourceID: "devis-view", Permission: access.PermissionRead,
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("without views, sharing a view should fail: %v", err)
	}

	service.WithViews(savedViews)

	if _, err := service.Share(asOwner(), access.GrantInput{
		MemberID: "camille", Level: access.LevelView, ResourceID: "model", Permission: access.PermissionRead,
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("a view model must not be shared: %v", err)
	}

	entries, err := service.ListForResource(asOwner(), access.LevelView, "devis-view")
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Fatalf("entries = %+v", entries)
	}

	share(t, service, "camille", access.LevelList, "chantier", access.PermissionRead)

	entries, err = service.ListForResource(asOwner(), access.LevelView, "devis-view")
	if err != nil || len(entries) != 1 || !entries[0].Inherited || entries[0].SourceName != "Project" {
		t.Fatalf("the list share should show as inherited on its views: %+v, %v", entries, err)
	}
}
