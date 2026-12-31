// Package access shares parts of the household with its members.
//
// A grant gives one member a permission (read or edit) on one resource of the
// hierarchy: a space, a folder, a list or an item. Rights descend: a grant on
// a space opens its folders, lists and items; a grant on a list opens all its
// items and views; a grant on a view opens that view alone, with the items it
// shows; a grant on an item opens the item and its sub-items. The parent rows
// that lead to a shared item show as a path, without their content.
//
// Administrators see everything and never need a grant. Readers are capped to
// read, whatever they were given.
package access

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/household"
	"girdra.dev/girdra/internal/ownerscope"
	"girdra.dev/girdra/internal/productivity"
)

// Level is the kind of resource a grant opens.
type Level string

const (
	LevelSpace  Level = "space"
	LevelFolder Level = "folder"
	LevelList   Level = "list"
	LevelItem   Level = "item"
	// LevelView opens one saved view of a list, and only the items it shows.
	LevelView Level = "view"
)

func validLevel(level Level) bool {
	switch level {
	case LevelSpace, LevelFolder, LevelList, LevelItem, LevelView:
		return true
	default:
		return false
	}
}

// Permission is what a member may do on a shared resource.
type Permission string

const (
	// PermissionNone means the resource is not shared.
	PermissionNone Permission = ""
	// PermissionRead lets the member see the resource.
	PermissionRead Permission = "read"
	// PermissionEdit lets the member change the resource and add items to it.
	PermissionEdit Permission = "edit"
)

func validPermission(permission Permission) bool {
	return permission == PermissionRead || permission == PermissionEdit
}

// rank orders permissions so that the widest one wins.
func rank(permission Permission) int {
	switch permission {
	case PermissionEdit:
		return 2
	case PermissionRead:
		return 1
	default:
		return 0
	}
}

// Widest returns the widest of two permissions.
func Widest(left, right Permission) Permission {
	if rank(right) > rank(left) {
		return right
	}

	return left
}

// Grant opens one resource to one member.
type Grant struct {
	ID         string
	OwnerID    string
	MemberID   string
	Level      Level
	ResourceID string
	Permission Permission
	GrantedBy  string
	Version    uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Repository stores the grants of a household.
type Repository interface {
	Create(context.Context, Grant) error
	Get(ctx context.Context, ownerID, id string) (Grant, error)
	// Find returns the grant of a member on a resource, archived or not.
	Find(ctx context.Context, ownerID, memberID string, level Level, resourceID string) (Grant, error)
	// ListByMember returns the active grants of a member.
	ListByMember(ctx context.Context, ownerID, memberID string) ([]Grant, error)
	// ListByResource returns the active grants on a resource.
	ListByResource(ctx context.Context, ownerID string, level Level, resourceID string) ([]Grant, error)
	Update(ctx context.Context, value Grant, expectedVersion uint64) (Grant, error)
}

// Members reads the members of the household.
type Members interface {
	Get(ctx context.Context, id string) (household.Member, error)
}

// Hierarchy reads the spaces, folders, lists and items being shared.
type Hierarchy interface {
	GetSpace(ctx context.Context, owner, id string) (productivity.Space, error)
	GetFolder(ctx context.Context, owner, id string) (productivity.Folder, error)
	GetList(ctx context.Context, owner, id string) (productivity.OrganizationList, error)
	GetItem(ctx context.Context, owner, id string) (productivity.Item, error)
	ListFolders(ctx context.Context, owner string, f productivity.OrganizationFilter) ([]productivity.Folder, error)
	ListLists(
		ctx context.Context,
		owner string,
		f productivity.OrganizationFilter,
	) ([]productivity.OrganizationList, error)
	ListItems(
		ctx context.Context,
		owner, listID string,
		f productivity.OrganizationFilter,
	) ([]productivity.Item, error)
}

// Views reads the saved views being shared.
type Views interface {
	GetView(ctx context.Context, owner, id string) (productivity.SavedView, error)
}

// Service grants, changes and revokes shares, and resolves what a member sees.
type Service struct {
	repository Repository
	members    Members
	hierarchy  Hierarchy
	views      Views
	now        func() time.Time
}

func NewService(repository Repository, members Members, hierarchy Hierarchy) *Service {
	return &Service{repository: repository, members: members, hierarchy: hierarchy, now: time.Now}
}

// WithViews lets views be shared one by one. Without it, a view grant is refused.
func (s *Service) WithViews(views Views) *Service {
	s.views = views

	return s
}

// view reads a shared view; only a view placed on a list can be shared.
func (s *Service) view(ctx context.Context, owner, id string) (productivity.SavedView, string, error) {
	if s.views == nil {
		return productivity.SavedView{}, "", domain.ErrNotFound
	}

	view, err := s.views.GetView(ctx, owner, id)
	if err != nil {
		return productivity.SavedView{}, "", err
	}

	location := view.EffectiveLocation()
	if view.IsArchived() || location == nil || location.Level != productivity.ViewLocationList || location.ID == "" ||
		view.Configuration == nil {
		return productivity.SavedView{}, "", fmt.Errorf("%w: seule une vue de liste se partage", domain.ErrInvalid)
	}

	return view, location.ID, nil
}

func requireAdmin(ctx context.Context) (string, actor.Actor, error) {
	owner, err := ownerscope.OwnerFromContext(ctx)
	if err != nil {
		return "", actor.Actor{}, err
	}

	current, ok := actor.From(ctx)
	if !ok || !current.IsAdmin() {
		return "", actor.Actor{}, domain.ErrForbidden
	}

	return owner, current, nil
}

// GrantInput shares one resource with one member.
type GrantInput struct {
	MemberID   string
	Level      Level
	ResourceID string
	Permission Permission
}

// Share gives a member a permission on a resource. Sharing again the same
// resource with the same member changes the permission of the existing grant.
func (s *Service) Share(ctx context.Context, input GrantInput) (Grant, error) {
	owner, current, err := requireAdmin(ctx)
	if err != nil {
		return Grant{}, err
	}

	input.ResourceID = strings.TrimSpace(input.ResourceID)
	if !validLevel(input.Level) || input.ResourceID == "" || !validPermission(input.Permission) {
		return Grant{}, fmt.Errorf("%w: partage incomplet", domain.ErrInvalid)
	}

	if err = s.checkMember(ctx, input.MemberID, input.Permission); err != nil {
		return Grant{}, err
	}

	if _, err = s.ancestors(ctx, owner, input.Level, input.ResourceID); err != nil {
		return Grant{}, err
	}

	now := s.now().UTC()

	existing, err := s.repository.Find(ctx, owner, input.MemberID, input.Level, input.ResourceID)
	if err == nil {
		expected := existing.Version
		existing.Permission, existing.GrantedBy, existing.UpdatedAt = input.Permission, current.Email, now
		existing.ArchivedAt = nil

		return s.repository.Update(ctx, existing, expected)
	}

	if !errors.Is(err, domain.ErrNotFound) {
		return Grant{}, err
	}

	grant := Grant{
		ID: uuid.NewV7().String(), OwnerID: owner, MemberID: input.MemberID, Level: input.Level,
		ResourceID: input.ResourceID, Permission: input.Permission, GrantedBy: current.Email, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}

	return grant, s.repository.Create(ctx, grant)
}

func (s *Service) checkMember(ctx context.Context, memberID string, permission Permission) error {
	member, err := s.members.Get(ctx, memberID)
	if err != nil {
		return err
	}

	if member.IsArchived() {
		return domain.ErrArchived
	}

	switch member.Role {
	case actor.RoleOwner, actor.RoleAdmin:
		return fmt.Errorf("%w: un administrateur voit déjà tout le foyer", domain.ErrInvalid)
	case actor.RoleReader:
		if permission == PermissionEdit {
			return fmt.Errorf("%w: un membre en lecture seule ne peut rien modifier", domain.ErrInvalid)
		}
	}

	return nil
}

// Update changes the permission of a grant.
func (s *Service) Update(ctx context.Context, id string, permission Permission, version uint64) (Grant, error) {
	owner, current, err := requireAdmin(ctx)
	if err != nil {
		return Grant{}, err
	}

	if !validPermission(permission) {
		return Grant{}, fmt.Errorf("%w: droit inconnu", domain.ErrInvalid)
	}

	grant, err := s.repository.Get(ctx, owner, id)
	if err != nil {
		return Grant{}, err
	}

	if grant.IsArchived() {
		return Grant{}, domain.ErrArchived
	}

	if grant.Version != version {
		return Grant{}, domain.ErrConflict
	}

	if err = s.checkMember(ctx, grant.MemberID, permission); err != nil {
		return Grant{}, err
	}

	grant.Permission, grant.GrantedBy, grant.UpdatedAt = permission, current.Email, s.now().UTC()

	return s.repository.Update(ctx, grant, version)
}

// Revoke stops sharing a resource with a member.
func (s *Service) Revoke(ctx context.Context, id string, version uint64) (Grant, error) {
	owner, _, err := requireAdmin(ctx)
	if err != nil {
		return Grant{}, err
	}

	grant, err := s.repository.Get(ctx, owner, id)
	if err != nil {
		return Grant{}, err
	}

	if grant.IsArchived() {
		return grant, nil
	}

	if grant.Version != version {
		return Grant{}, domain.ErrConflict
	}

	now := s.now().UTC()
	grant.ArchivedAt, grant.UpdatedAt = &now, now

	return s.repository.Update(ctx, grant, version)
}

// Entry is a grant that applies to a resource, directly or through one of
// the resources above it.
type Entry struct {
	Grant
	// Inherited is true when the grant is on an ancestor of the resource.
	Inherited bool
	// SourceName names the resource the grant is on.
	SourceName string
}

// ListForResource returns the grants that open a resource: its own, then the
// ones inherited from the resources above it.
func (s *Service) ListForResource(ctx context.Context, level Level, resourceID string) ([]Entry, error) {
	owner, _, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}

	if !validLevel(level) || strings.TrimSpace(resourceID) == "" {
		return nil, fmt.Errorf("%w: ressource inconnue", domain.ErrInvalid)
	}

	chain, err := s.ancestors(ctx, owner, level, resourceID)
	if err != nil {
		return nil, err
	}

	result := []Entry{}

	for index, node := range chain {
		grants, listErr := s.repository.ListByResource(ctx, owner, node.level, node.id)
		if listErr != nil {
			return nil, listErr
		}

		for _, grant := range grants {
			result = append(result, Entry{Grant: grant, Inherited: index > 0, SourceName: node.name})
		}
	}

	return result, nil
}

// ListForMember returns the active grants of a member.
func (s *Service) ListForMember(ctx context.Context, memberID string) ([]Grant, error) {
	owner, _, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}

	return s.repository.ListByMember(ctx, owner, memberID)
}

type node struct {
	level Level
	id    string
	name  string
}

// ancestors returns the resource itself, then every resource above it, from
// the closest to the space. It fails when the resource does not exist.
func (s *Service) ancestors(ctx context.Context, owner string, level Level, id string) ([]node, error) {
	chain := []node{}

	if level == LevelView {
		view, listID, err := s.view(ctx, owner, id)
		if err != nil {
			return nil, err
		}

		chain = append(chain, node{LevelView, view.ID, view.Name})
		level, id = LevelList, listID
	}

	if level == LevelItem {
		seen := map[string]bool{}

		for id != "" && !seen[id] {
			seen[id] = true

			item, err := s.hierarchy.GetItem(ctx, owner, id)
			if err != nil {
				return nil, err
			}

			chain = append(chain, node{LevelItem, item.ID, item.Title})
			if item.ParentID == "" {
				level, id = LevelList, item.ListID

				break
			}

			id = item.ParentID
		}
	}

	if level == LevelList {
		list, err := s.hierarchy.GetList(ctx, owner, id)
		if err != nil {
			return nil, err
		}

		chain = append(chain, node{LevelList, list.ID, list.Name})

		level, id = LevelFolder, list.FolderID
		if list.FolderID == "" {
			level, id = LevelSpace, list.SpaceID
		}
	}

	if level == LevelFolder && id != "" {
		folder, err := s.hierarchy.GetFolder(ctx, owner, id)
		if err != nil {
			return nil, err
		}

		chain = append(chain, node{LevelFolder, folder.ID, folder.Name})
		level, id = LevelSpace, folder.SpaceID
	}

	if level == LevelSpace && id != "" {
		space, err := s.hierarchy.GetSpace(ctx, owner, id)
		if err != nil {
			return nil, err
		}

		chain = append(chain, node{LevelSpace, space.ID, space.Name})
	}

	return chain, nil
}
