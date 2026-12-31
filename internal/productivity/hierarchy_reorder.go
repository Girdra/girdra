package productivity

import (
	"context"
	"fmt"
	"strings"

	"girdra.dev/girdra/internal/domain"
)

type HierarchyOrderTarget struct {
	ID      string
	Version uint64
	Order   int
}

type HierarchyOrderKind string

const (
	HierarchyOrderSpaces  HierarchyOrderKind = "space"
	HierarchyOrderFolders HierarchyOrderKind = "folder"
	HierarchyOrderLists   HierarchyOrderKind = "list"
)

// HierarchyReorderRepository applies validated rank changes atomically.
type HierarchyReorderRepository interface {
	ReorderSpaces(context.Context, string, []HierarchyOrderTarget) error
	ReorderFolders(context.Context, string, []HierarchyOrderTarget) error
	ReorderLists(context.Context, string, []HierarchyOrderTarget) error
}

type hierarchyOrderLookup func(id string) (version uint64, parent, subParent string, err error)

func validateHierarchyOrderTargets(
	targets []HierarchyOrderTarget,
	lookup hierarchyOrderLookup,
) error {
	seen := make(map[string]struct{}, len(targets))
	parent, subParent := "", ""

	for index, target := range targets {
		if strings.TrimSpace(target.ID) == "" || target.Version == 0 ||
			target.Order < 0 || target.Order > maxHierarchyOrder {
			return fmt.Errorf("%w: cible de réordonnancement invalide", domain.ErrInvalid)
		}

		if _, exists := seen[target.ID]; exists {
			return fmt.Errorf("%w: cible de réordonnancement dupliquée", domain.ErrInvalid)
		}

		seen[target.ID] = struct{}{}

		version, currentParent, currentSubParent, err := lookup(target.ID)
		if err != nil {
			return err
		}

		if version != target.Version {
			return domain.ErrConflict
		}

		if index == 0 {
			parent, subParent = currentParent, currentSubParent

			continue
		}

		if parent != currentParent || subParent != currentSubParent {
			return fmt.Errorf("%w: éléments de plusieurs emplacements", domain.ErrInvalid)
		}
	}

	return nil
}

// ReorderHierarchy checks that every target is active, current and a sibling of
// the others, then sends the complete rank change set to one atomic repository call.
func (s *OrganizationService) ReorderHierarchy(
	ctx context.Context,
	owner string,
	kind HierarchyOrderKind,
	targets []HierarchyOrderTarget,
) ([]HierarchyOrderTarget, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}

	if len(targets) == 0 || len(targets) > 1000 {
		return nil, fmt.Errorf("%w: lot de réordonnancement invalide", domain.ErrInvalid)
	}

	reorderer, ok := s.repository.(HierarchyReorderRepository)
	if !ok {
		return nil, fmt.Errorf("%w: réordonnancement hiérarchique indisponible", domain.ErrInvalid)
	}

	var err error

	switch kind {
	case HierarchyOrderSpaces:
		err = s.reorderSpaces(ctx, owner, targets, reorderer)
	case HierarchyOrderFolders:
		err = s.reorderFolders(ctx, owner, targets, reorderer)
	case HierarchyOrderLists:
		err = s.reorderLists(ctx, owner, targets, reorderer)
	default:
		return nil, fmt.Errorf("%w: niveau de réordonnancement inconnu", domain.ErrInvalid)
	}

	if err != nil {
		return nil, err
	}

	result := make([]HierarchyOrderTarget, len(targets))
	for index, target := range targets {
		result[index] = HierarchyOrderTarget{
			ID: target.ID, Version: target.Version + 1, Order: target.Order,
		}
	}

	return result, nil
}

func (s *OrganizationService) reorderSpaces(
	ctx context.Context,
	owner string,
	targets []HierarchyOrderTarget,
	reorderer HierarchyReorderRepository,
) error {
	hierarchy, err := s.hierarchyRepository()
	if err != nil {
		return err
	}

	active := false

	spaces, err := hierarchy.ListSpaces(ctx, owner, OrganizationFilter{Archived: &active})
	if err != nil {
		return err
	}

	if err = validateHierarchyOrderTargets(targets, func(id string) (uint64, string, string, error) {
		for _, space := range spaces {
			if space.ID == id {
				return space.Version, "", "", nil
			}
		}

		return 0, "", "", domain.ErrNotFound
	}); err != nil {
		return err
	}

	return reorderer.ReorderSpaces(ctx, owner, targets)
}

func (s *OrganizationService) reorderFolders(
	ctx context.Context,
	owner string,
	targets []HierarchyOrderTarget,
	reorderer HierarchyReorderRepository,
) error {
	hierarchy, err := s.hierarchyRepository()
	if err != nil {
		return err
	}

	active := false

	folders, err := hierarchy.ListFolders(ctx, owner, OrganizationFilter{Archived: &active})
	if err != nil {
		return err
	}

	if err = validateHierarchyOrderTargets(targets, func(id string) (uint64, string, string, error) {
		for _, folder := range folders {
			if folder.ID == id {
				return folder.Version, folder.SpaceID, "", nil
			}
		}

		return 0, "", "", domain.ErrNotFound
	}); err != nil {
		return err
	}

	return reorderer.ReorderFolders(ctx, owner, targets)
}

func (s *OrganizationService) reorderLists(
	ctx context.Context,
	owner string,
	targets []HierarchyOrderTarget,
	reorderer HierarchyReorderRepository,
) error {
	active := false

	lists, err := s.repository.ListOrganizationLists(ctx, owner, OrganizationFilter{Archived: &active})
	if err != nil {
		return err
	}

	if err = validateHierarchyOrderTargets(targets, func(id string) (uint64, string, string, error) {
		for _, list := range lists {
			if list.ID == id {
				return list.Version, list.SpaceID, list.FolderID, nil
			}
		}

		return 0, "", "", domain.ErrNotFound
	}); err != nil {
		return err
	}

	return reorderer.ReorderLists(ctx, owner, targets)
}
