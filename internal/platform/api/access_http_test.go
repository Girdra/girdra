package api

import (
	"context"
	"errors"
	"sync"
	"testing"

	"go.girdra.dev/girdra/internal/access"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/assignment"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/notification"
	"go.girdra.dev/girdra/internal/ownerscope"
	"go.girdra.dev/girdra/internal/productivity"
)

type memoryAccessGrants struct {
	mu     sync.Mutex
	values []access.Grant
}

func (r *memoryAccessGrants) Create(_ context.Context, value access.Grant) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.values = append(r.values, value)

	return nil
}

func (r *memoryAccessGrants) first(match func(access.Grant) bool) (access.Grant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, value := range r.values {
		if match(value) {
			return value, nil
		}
	}

	return access.Grant{}, domain.ErrNotFound
}

func (r *memoryAccessGrants) all(match func(access.Grant) bool) []access.Grant {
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

func (r *memoryAccessGrants) Get(_ context.Context, ownerID, id string) (access.Grant, error) {
	return r.first(func(value access.Grant) bool { return value.OwnerID == ownerID && value.ID == id })
}

func (r *memoryAccessGrants) Find(
	_ context.Context,
	ownerID, memberID string,
	level access.Level,
	resourceID string,
) (access.Grant, error) {
	return r.first(func(value access.Grant) bool {
		return value.OwnerID == ownerID && value.MemberID == memberID && value.Level == level &&
			value.ResourceID == resourceID
	})
}

func (r *memoryAccessGrants) ListByMember(_ context.Context, ownerID, memberID string) ([]access.Grant, error) {
	return r.all(func(value access.Grant) bool { return value.OwnerID == ownerID && value.MemberID == memberID }), nil
}

func (r *memoryAccessGrants) ListByResource(
	_ context.Context,
	ownerID string,
	level access.Level,
	resourceID string,
) ([]access.Grant, error) {
	return r.all(func(value access.Grant) bool {
		return value.OwnerID == ownerID && value.Level == level && value.ResourceID == resourceID
	}), nil
}

func (r *memoryAccessGrants) Update(_ context.Context, value access.Grant, expected uint64) (access.Grant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for index, current := range r.values {
		if current.ID == value.ID && current.Version == expected {
			value.Version = expected + 1
			r.values[index] = value

			return value, nil
		}
	}

	return access.Grant{}, domain.ErrConflict
}

func TestMembersOnlySeeAndChangeWhatIsShared(t *testing.T) {
	handler, repo := organizationHTTPHandler(t)

	owner, err := handler.currentUserID()
	if err != nil {
		t.Fatal(err)
	}

	repo.spaces["maison"] = productivity.Space{ID: "maison", OwnerID: owner, Name: "Maison", Version: 1}
	repo.spaces["bureau"] = productivity.Space{ID: "bureau", OwnerID: owner, Name: "Bureau", Version: 1}
	repo.lists["chantier"] = productivity.OrganizationList{
		ID: "chantier", OwnerID: owner, Name: "Chantier", SpaceID: "maison", Domain: "personal", Version: 1,
	}
	repo.lists["impots"] = productivity.OrganizationList{
		ID: "impots", OwnerID: owner, Name: "Taxes", SpaceID: "bureau", Domain: "personal", Version: 1,
	}

	for _, value := range []productivity.Item{
		{ID: "cuisine", Title: "Cuisine", Description: "Plan complet"},
		{ID: "plan", ParentID: "cuisine", Title: "Plan de travail"},
		{ID: "salon", Title: "Salon"},
	} {
		value.OwnerID, value.ListID, value.Type, value.Status, value.Version = owner, "chantier", "task", "To do", 1
		repo.items[value.ID] = value
	}

	members := &memoryHouseholdMembers{values: []household.Member{{
		ID: "camille", OwnerID: owner, Email: "camille@example.com", Role: actor.RoleMember,
		Status: household.StatusActive, Version: 1,
	}}}
	ConfigureAccess(
		handler,
		access.NewService(&memoryAccessGrants{}, household.NewService(members, nil, nil), handler.organization),
	)

	ownerCtx := actor.With(ownerscope.WithOwner(context.Background(), owner), actor.Owner(owner, "", ""))
	if _, err = handler.createAccessGrant(ownerCtx, &accessGrantCreateInput{Body: struct {
		MemberID   string `json:"memberId"`
		Level      string `json:"level"      enum:"space,folder,list,item,view"`
		ResourceID string `json:"resourceId"`
		Permission string `json:"permission" enum:"read,edit"`
	}{MemberID: "camille", Level: "item", ResourceID: "plan", Permission: "edit"}}); err != nil {
		t.Fatal(err)
	}

	ctx := actor.With(ownerscope.WithOwner(context.Background(), owner), members.values[0].Actor())

	spaces, err := handler.listSpaces(ctx, &hierarchyQuery{})
	if err != nil || len(spaces.Body) != 1 || spaces.Body[0].ID != "maison" {
		t.Fatalf("spaces = %+v, %v", spaces, err)
	}

	lists, err := handler.listOrganizationLists(ctx, &organizationListQuery{})
	if err != nil || len(lists.Body) != 1 || lists.Body[0].Access != "path" {
		t.Fatalf("lists = %+v, %v", lists, err)
	}

	items, err := handler.listOrganizationItems(ctx, &organizationItemsQuery{ListID: "chantier"})
	if err != nil || len(items.Body) != 2 {
		t.Fatalf("items = %+v, %v", items, err)
	}

	for _, body := range items.Body {
		switch body.ID {
		case "cuisine":
			if !body.AccessPath || body.Description != "" {
				t.Fatalf("parent row = %+v", body)
			}
		case "plan":
			if body.Access != "edit" || body.AccessPath {
				t.Fatalf("shared row = %+v", body)
			}
		default:
			t.Fatalf("unexpected row %s", body.ID)
		}
	}

	if _, err = handler.listOrganizationItems(ctx, &organizationItemsQuery{ListID: "impots"}); !isStatus(err, 404) {
		t.Fatalf("a list that is not shared reads as missing: %v", err)
	}

	if _, err = handler.getOrganizationItem(ctx, &idInput{ID: "salon"}); !isStatus(err, 404) {
		t.Fatalf("a sibling that is not shared reads as missing: %v", err)
	}

	if _, err = handler.archiveOrganizationItem(ctx, &versionInput{ID: "cuisine", Body: struct {
		Version uint64 `json:"version" minimum:"1"`
	}{Version: 1}}); !isStatus(err, 403) {
		t.Fatalf("a path row cannot be changed: %v", err)
	}

	if err = handler.requireCreatePermission(ctx, owner, "chantier", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("no new top-level item in a list shared through one item: %v", err)
	}

	if err = handler.requireCreatePermission(ctx, owner, "chantier", "plan"); err != nil {
		t.Fatalf("sub-items may be added under the shared item: %v", err)
	}

	archived, err := handler.archiveOrganizationItem(ctx, &versionInput{ID: "plan", Body: struct {
		Version uint64 `json:"version" minimum:"1"`
	}{Version: 1}})
	if err != nil || archived.Body.ArchivedAt == nil {
		t.Fatalf("the shared item is editable: %+v, %v", archived, err)
	}
}

func isStatus(err error, status int) bool {
	var model interface{ GetStatus() int }

	return errors.As(err, &model) && model.GetStatus() == status
}

type memorySharedViews map[string]productivity.SavedView

func (v memorySharedViews) GetView(_ context.Context, _, id string) (productivity.SavedView, error) {
	if value, ok := v[id]; ok {
		return value, nil
	}

	return productivity.SavedView{}, domain.ErrNotFound
}

func TestMemberSeesOnlyTheItemsOfASharedView(t *testing.T) {
	handler, repo := organizationHTTPHandler(t)

	owner, err := handler.currentUserID()
	if err != nil {
		t.Fatal(err)
	}

	repo.spaces["maison"] = productivity.Space{ID: "maison", OwnerID: owner, Name: "Maison", Version: 1}
	repo.lists["chantier"] = productivity.OrganizationList{
		ID: "chantier", OwnerID: owner, Name: "Chantier", SpaceID: "maison", Domain: "personal", Version: 1,
	}

	for _, value := range []productivity.Item{
		{ID: "cuisine", Title: "Cuisine", Status: "En cours"},
		{ID: "devis", ParentID: "cuisine", Title: "Estimate", Status: "To do"},
		{ID: "salon", Title: "Salon", Status: "En cours"},
	} {
		value.OwnerID, value.ListID, value.Type, value.Version = owner, "chantier", "task", 1
		repo.items[value.ID] = value
	}

	members := &memoryHouseholdMembers{values: []household.Member{{
		ID: "camille", OwnerID: owner, Email: "camille@example.com", Role: actor.RoleMember,
		Status: household.StatusActive, Version: 1,
	}}}
	views := memorySharedViews{"todo": {
		ID: "todo", OwnerID: owner, Name: "To do",
		Location: &productivity.ViewLocation{Level: productivity.ViewLocationList, ID: "chantier"},
		Configuration: &productivity.ViewConfiguration{
			Kind: productivity.ViewList, ListIDs: []string{"chantier"},
			Filters: []productivity.ViewFilter{{Field: "status", Operator: "in", Values: []string{"To do"}}},
		},
	}}
	ConfigureAccess(handler, access.NewService(
		&memoryAccessGrants{}, household.NewService(members, nil, nil), handler.organization,
	).WithViews(views))

	ownerCtx := actor.With(ownerscope.WithOwner(context.Background(), owner), actor.Owner(owner, "", ""))
	if _, err = handler.createAccessGrant(ownerCtx, &accessGrantCreateInput{Body: struct {
		MemberID   string `json:"memberId"`
		Level      string `json:"level"      enum:"space,folder,list,item,view"`
		ResourceID string `json:"resourceId"`
		Permission string `json:"permission" enum:"read,edit"`
	}{MemberID: "camille", Level: "view", ResourceID: "todo", Permission: "read"}}); err != nil {
		t.Fatal(err)
	}

	ctx := actor.With(ownerscope.WithOwner(context.Background(), owner), members.values[0].Actor())

	lists, err := handler.listOrganizationLists(ctx, &organizationListQuery{})
	if err != nil || len(lists.Body) != 1 || lists.Body[0].Access != "views" {
		t.Fatalf("lists = %+v, %v", lists, err)
	}

	items, err := handler.listOrganizationItems(ctx, &organizationItemsQuery{ListID: "chantier"})
	if err != nil || len(items.Body) != 2 {
		t.Fatalf("items = %+v, %v", items, err)
	}

	for _, body := range items.Body {
		if (body.ID == "cuisine") != body.AccessPath || (body.ID == "devis" && body.Access != "read") {
			t.Fatalf("row = %+v", body)
		}
	}

	if _, err = handler.getOrganizationItem(ctx, &idInput{ID: "salon"}); !isStatus(err, 404) {
		t.Fatalf("an item the view does not show reads as missing: %v", err)
	}
}

func TestAssigneesMustSeeTheItem(t *testing.T) {
	handler, repo := organizationHTTPHandler(t)

	owner, err := handler.currentUserID()
	if err != nil {
		t.Fatal(err)
	}

	repo.spaces["maison"] = productivity.Space{ID: "maison", OwnerID: owner, Name: "Maison", Version: 1}
	repo.lists["courses"] = productivity.OrganizationList{
		ID: "courses", OwnerID: owner, Name: "Courses", SpaceID: "maison", Domain: "personal", Version: 1,
	}
	repo.items["lait"] = productivity.Item{
		ID: "lait", OwnerID: owner, ListID: "courses", Type: "task", Title: "Milk", Status: "To do", Version: 1,
	}

	members := &memoryHouseholdMembers{values: []household.Member{{
		ID: "camille", OwnerID: owner, Email: "camille@example.com", Name: "Camille", Role: actor.RoleMember,
		Status: household.StatusActive, Version: 1,
	}}}
	people := household.NewService(members, nil, nil)
	sharing := access.NewService(&memoryAccessGrants{}, people, handler.organization)
	ConfigureAccess(handler, sharing)

	service := assignment.NewService(people, sharing, handler.organization, nopInbox{})
	handler.organization.WithAssignees(service)
	ConfigureAssignment(handler, service)

	ownerCtx := actor.With(ownerscope.WithOwner(context.Background(), owner), actor.Owner(owner, "", ""))

	candidates, err := handler.listAssigneeCandidates(ownerCtx, &idInput{ID: "lait"})
	if err != nil || len(candidates.Body.Candidates) != 2 || candidates.Body.Candidates[1].Access {
		t.Fatalf("candidates = %+v, %v", candidates, err)
	}

	item := repo.items["lait"]
	item.Assignees = []string{"camille"}

	if _, err = handler.organization.UpdateItem(ownerCtx, item); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("a member who cannot see the item cannot be assigned: %v", err)
	}

	if _, err = sharing.Share(ownerCtx, access.GrantInput{
		MemberID: "camille", Level: access.LevelItem, ResourceID: "lait", Permission: access.PermissionRead,
	}); err != nil {
		t.Fatal(err)
	}

	updated, err := handler.organization.UpdateItem(ownerCtx, item)
	if err != nil || len(updated.Assignees) != 1 {
		t.Fatalf("a member who sees the item can be assigned: %+v, %v", updated.Assignees, err)
	}
}

type nopInbox struct{}

func (nopInbox) NotifyInboxEvent(context.Context, notification.InboxEvent) (notification.Notification, error) {
	return notification.Notification{}, nil
}
