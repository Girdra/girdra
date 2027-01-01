package access

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/ownerscope"
	"go.girdra.dev/girdra/internal/productivity"
)

// Scope is what the connected person may see and change, resolved once per
// request. A full scope (owner, administrator, or no actor at all) opens
// everything.
type Scope struct {
	full     bool
	readOnly bool

	spaces  map[string]bool
	folders map[string]bool
	// lists holds the permission of each list opened in full (directly, or
	// through its folder or space).
	lists map[string]Permission
	// pathLists are lists shown only because one of their items is shared.
	pathLists map[string]bool
	// items holds the permission of shared items and of their sub-items, for
	// lists that are not opened in full.
	items map[string]Permission
	// pathItems are the parent rows that lead to a shared item.
	pathItems map[string]bool
	// views holds the permission of the views shared one by one.
	views map[string]Permission
	// viewLists are lists shown only through views shared one by one: only
	// those views show in them.
	viewLists map[string]bool

	listSpaces  map[string]string
	listFolders map[string]string
	// me is the assignee ID of the person, for views filtered on “assigned to me”.
	me string
}

// FullScope opens the whole household.
func FullScope() *Scope { return &Scope{full: true} }

// Full reports whether the scope opens the whole household.
func (s *Scope) Full() bool { return s == nil || s.full }

// ReadOnly reports whether the person may change nothing.
func (s *Scope) ReadOnly() bool { return s != nil && !s.full && s.readOnly }

func (s *Scope) cap(permission Permission) Permission {
	if s.readOnly && permission != PermissionNone {
		return PermissionRead
	}

	return permission
}

// SpaceVisible reports whether a space shows in the navigation.
func (s *Scope) SpaceVisible(id string) bool { return s.Full() || s.spaces[id] }

// FolderVisible reports whether a folder shows in the navigation.
func (s *Scope) FolderVisible(id string) bool { return s.Full() || s.folders[id] }

// ListPermission is the permission on a whole list; PermissionNone when the
// list is not opened in full (it may still show as a path).
func (s *Scope) ListPermission(id string) Permission {
	if s.Full() {
		return PermissionEdit
	}

	return s.cap(s.lists[id])
}

// ListVisible reports whether a list shows, in full or as a path.
func (s *Scope) ListVisible(id string) bool {
	return s.Full() || s.lists[id] != PermissionNone || s.pathLists[id]
}

// ViewVisible reports whether a saved view shows: the views of a list opened
// in full, the views shared one by one, and the views of a list shown as a
// path to a shared item. A view model never shows.
func (s *Scope) ViewVisible(view productivity.SavedView) bool {
	if s.Full() {
		return true
	}

	location := view.EffectiveLocation()
	if location == nil || location.Level != productivity.ViewLocationList {
		return false
	}

	switch {
	case s.lists[location.ID] != PermissionNone, s.views[view.ID] != PermissionNone:
		return true
	case s.viewLists[location.ID]:
		return false
	default:
		return s.pathLists[location.ID]
	}
}

// ViewsOnly reports whether a list shows only through views shared one by one.
func (s *Scope) ViewsOnly(listID string) bool {
	return !s.Full() && s.lists[listID] == PermissionNone && s.viewLists[listID]
}

// ItemPermission is the permission on one item: its list's, or the one of
// a shared item it is (or descends from).
func (s *Scope) ItemPermission(item productivity.Item) Permission {
	if s.Full() {
		return PermissionEdit
	}

	return s.cap(Widest(s.lists[item.ListID], s.items[item.ID]))
}

// IsPath reports whether an item shows only as a parent row leading to a
// shared item.
func (s *Scope) IsPath(item productivity.Item) bool {
	return !s.Full() && s.ItemPermission(item) == PermissionNone && s.pathItems[item.ID]
}

// ItemVisible reports whether an item shows, in full or as a path.
func (s *Scope) ItemVisible(item productivity.Item) bool {
	return s.ItemPermission(item) != PermissionNone || s.IsPath(item)
}

// CanCreateIn reports whether a new item may be added to a list, at the top
// level or under parent (which may be empty).
func (s *Scope) CanCreateIn(listID string, parent *productivity.Item) bool {
	if s.ListPermission(listID) == PermissionEdit {
		return true
	}

	return parent != nil && parent.ListID == listID && s.ItemPermission(*parent) == PermissionEdit
}

// Present prepares an item for the person: path rows lose their content and
// amounts are removed without the right to see finances. ok is false when the
// item must not be shown at all.
func (s *Scope) Present(item productivity.Item) (productivity.Item, bool) {
	if s.Full() {
		return item, true
	}

	if !s.ItemVisible(item) {
		return productivity.Item{}, false
	}

	if s.IsPath(item) {
		return productivity.Item{
			ID: item.ID, PublicID: item.PublicID, ListID: item.ListID, OwnerID: item.OwnerID, Type: item.Type,
			Title: item.Title, Status: item.Status, Order: item.Order, ParentID: item.ParentID,
			ParentType: item.ParentType, Depth: item.Depth, IsParent: item.IsParent, Version: item.Version,
			Archive: item.Archive, CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
		}, true
	}

	return item, true
}

// FilterItems keeps the items the person may see, prepared by Present.
func (s *Scope) FilterItems(items []productivity.Item) []productivity.Item {
	if s.Full() {
		return items
	}

	result := make([]productivity.Item, 0, len(items))

	for _, item := range items {
		if presented, ok := s.Present(item); ok {
			result = append(result, presented)
		}
	}

	return result
}

// ScopeFor resolves what the connected person may see.
func (s *Service) ScopeFor(ctx context.Context) (*Scope, error) {
	person, ok := actor.From(ctx)
	if !ok || person.IsAdmin() {
		return FullScope(), nil
	}

	owner, err := ownerscope.OwnerFromContext(ctx)
	if err != nil {
		return nil, err
	}

	return s.ScopeForActor(ctx, owner, person)
}

// ScopeForActor resolves what a person of the household of owner may see,
// whoever is connected: it checks that a member can see an item before it is
// assigned to them.
func (s *Service) ScopeForActor(ctx context.Context, owner string, person actor.Actor) (*Scope, error) {
	if person.IsAdmin() {
		return FullScope(), nil
	}

	var err error

	grants := []Grant{}
	if person.MemberID != "" {
		grants, err = s.repository.ListByMember(ctx, owner, person.MemberID)
		if err != nil {
			return nil, err
		}
	}

	folders, err := s.hierarchy.ListFolders(ctx, owner, productivity.OrganizationFilter{})
	if err != nil {
		return nil, err
	}

	lists, err := s.hierarchy.ListLists(ctx, owner, productivity.OrganizationFilter{})
	if err != nil {
		return nil, err
	}

	scope := Resolve(person, grants, folders, lists)

	return scope, s.openShared(ctx, scope, owner, grants)
}

// Resolve computes the spaces, folders and lists a person sees from their
// grants. Item grants are opened separately, since they need the items.
func Resolve(
	person actor.Actor,
	grants []Grant,
	folders []productivity.Folder,
	lists []productivity.OrganizationList,
) *Scope {
	if person.IsAdmin() {
		return FullScope()
	}

	scope := &Scope{
		readOnly: person.Role == actor.RoleReader, me: person.MemberID,
		spaces: map[string]bool{}, folders: map[string]bool{}, lists: map[string]Permission{},
		pathLists: map[string]bool{}, items: map[string]Permission{}, pathItems: map[string]bool{},
		views: map[string]Permission{}, viewLists: map[string]bool{},
		listSpaces: map[string]string{}, listFolders: map[string]string{},
	}

	spaceGrants, folderGrants, listGrants := map[string]Permission{}, map[string]Permission{}, map[string]Permission{}

	for _, grant := range grants {
		if grant.IsArchived() {
			continue
		}

		switch grant.Level {
		case LevelSpace:
			spaceGrants[grant.ResourceID] = Widest(spaceGrants[grant.ResourceID], grant.Permission)
		case LevelFolder:
			folderGrants[grant.ResourceID] = Widest(folderGrants[grant.ResourceID], grant.Permission)
		case LevelList:
			listGrants[grant.ResourceID] = Widest(listGrants[grant.ResourceID], grant.Permission)
		case LevelItem, LevelView:
		}
	}

	folderSpace := map[string]string{}

	for _, folder := range folders {
		folderSpace[folder.ID] = folder.SpaceID
		if spaceGrants[folder.SpaceID] != PermissionNone || folderGrants[folder.ID] != PermissionNone {
			scope.folders[folder.ID] = true
			scope.spaces[folder.SpaceID] = true
		}
	}

	for id := range spaceGrants {
		scope.spaces[id] = true
	}

	for _, list := range lists {
		spaceID := list.SpaceID
		if spaceID == "" {
			spaceID = folderSpace[list.FolderID]
		}

		scope.listSpaces[list.ID], scope.listFolders[list.ID] = spaceID, list.FolderID

		permission := Widest(listGrants[list.ID], Widest(folderGrants[list.FolderID], spaceGrants[spaceID]))
		if permission == PermissionNone {
			continue
		}

		scope.lists[list.ID] = permission
		scope.showPath(list.ID)
	}

	return scope
}

// showPath makes the space and folder of a list visible in the navigation.
func (s *Scope) showPath(listID string) {
	if spaceID := s.listSpaces[listID]; spaceID != "" {
		s.spaces[spaceID] = true
	}

	if folderID := s.listFolders[listID]; folderID != "" {
		s.folders[folderID] = true
	}
}

// openShared opens the shared items and views, with the parent rows that
// lead to them, in the lists that are not opened in full.
func (s *Service) openShared(ctx context.Context, scope *Scope, owner string, grants []Grant) error {
	itemGrants, sharedViews := map[string][]Grant{}, map[string][]SharedView{}

	for _, grant := range grants {
		if grant.IsArchived() {
			continue
		}

		switch grant.Level {
		case LevelItem:
			listID, err := s.itemList(ctx, owner, grant)
			if err != nil {
				return err
			}

			if listID != "" && scope.lists[listID] == PermissionNone {
				itemGrants[listID] = append(itemGrants[listID], grant)
			}
		case LevelView:
			view, listID, err := s.view(ctx, owner, grant.ResourceID)
			if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrInvalid) {
				continue
			}

			if err != nil {
				return err
			}

			if scope.lists[listID] == PermissionNone {
				sharedViews[listID] = append(sharedViews[listID], SharedView{View: view, Permission: grant.Permission})
			}
		case LevelSpace, LevelFolder, LevelList:
		}
	}

	for listID, listGrants := range itemGrants {
		items, err := s.hierarchy.ListItems(ctx, owner, listID, productivity.OrganizationFilter{})
		if err != nil {
			return err
		}

		scope.OpenItems(listID, items, listGrants)
	}

	for listID, views := range sharedViews {
		list, err := s.hierarchy.GetList(ctx, owner, listID)
		if err != nil {
			return err
		}

		items, err := s.hierarchy.ListItems(ctx, owner, listID, productivity.OrganizationFilter{})
		if err != nil {
			return err
		}

		scope.OpenViews(listID, items, list.ClosedStatuses(), views, s.now())
	}

	return nil
}

// itemList finds the list of a shared item; a deleted item opens nothing.
func (s *Service) itemList(ctx context.Context, owner string, grant Grant) (string, error) {
	item, err := s.hierarchy.GetItem(ctx, owner, grant.ResourceID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", nil
	}

	return item.ListID, err
}

// SharedView is a view shared one by one, with its permission.
type SharedView struct {
	View       productivity.SavedView
	Permission Permission
}

// OpenViews opens, inside one list, the views shared one by one and the items
// they show, with the parent rows that lead to them. The list shows only
// these views.
func (s *Scope) OpenViews(
	listID string,
	items []productivity.Item,
	closedStatuses []string,
	views []SharedView,
	now time.Time,
) {
	if s.Full() || len(views) == 0 {
		return
	}

	parents := make(map[string]string, len(items))
	for _, item := range items {
		parents[item.ID] = item.ParentID
	}

	for _, shared := range views {
		s.views[shared.View.ID] = Widest(s.views[shared.View.ID], shared.Permission)

		if shared.View.Configuration == nil {
			continue
		}

		for _, item := range productivity.MatchView(*shared.View.Configuration, items, closedStatuses, now, s.me) {
			s.items[item.ID] = Widest(s.items[item.ID], shared.Permission)

			visited := map[string]bool{item.ID: true}
			for id := parents[item.ID]; id != "" && !visited[id]; id = parents[id] {
				visited[id] = true
				s.pathItems[id] = true
			}
		}
	}

	s.viewLists[listID] = true
	s.pathLists[listID] = true
	s.showPath(listID)
}

// OpenItems opens, inside one list, the items shared by grants, their
// sub-items, and the parent rows that lead to them.
func (s *Scope) OpenItems(listID string, items []productivity.Item, grants []Grant) {
	if s.Full() {
		return
	}

	direct := map[string]Permission{}
	for _, grant := range grants {
		direct[grant.ResourceID] = Widest(direct[grant.ResourceID], grant.Permission)
	}

	parents := make(map[string]string, len(items))
	for _, item := range items {
		parents[item.ID] = item.ParentID
	}

	opened := false

	for _, item := range items {
		// The permission of an item is the widest among itself and its ancestors.
		permission, seen := PermissionNone, map[string]bool{}
		for id := item.ID; id != "" && !seen[id]; id = parents[id] {
			seen[id] = true
			permission = Widest(permission, direct[id])
		}

		if permission == PermissionNone {
			continue
		}

		opened = true
		s.items[item.ID] = Widest(s.items[item.ID], permission)

		if direct[item.ID] == PermissionNone {
			continue
		}

		visited := map[string]bool{item.ID: true}
		for id := parents[item.ID]; id != "" && !visited[id]; id = parents[id] {
			visited[id] = true
			s.pathItems[id] = true
		}
	}

	if opened {
		s.pathLists[listID] = true
		s.showPath(listID)
	}
}
