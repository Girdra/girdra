package productivity

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"girdra.dev/girdra/internal/domain"
)

// MaxSlugLength bounds the readable address segment of a space, folder or list.
const MaxSlugLength = 60

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	// An address segment falls back to the identifier when no slug is set, so a
	// slug must never look like an identifier (UUID) and shadow another node.
	slugUUIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// NormalizeSlug trims and lower-cases a slug; an empty result means "no slug":
// the address then uses the identifier, as before slugs existed.
func NormalizeSlug(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// ValidateSlug checks the format of a normalized slug. Uniqueness among the
// siblings of the node is checked by the service, which sees the hierarchy.
func ValidateSlug(value string) error {
	if value == "" {
		return nil
	}

	if len(value) > MaxSlugLength {
		return fmt.Errorf("%w: adresse trop longue (%d caractères maximum)", domain.ErrInvalid, MaxSlugLength)
	}

	if !slugPattern.MatchString(value) {
		return fmt.Errorf(
			"%w: adresse invalide : lettres minuscules sans accent, chiffres et tirets uniquement",
			domain.ErrInvalid,
		)
	}

	if slugUUIDPattern.MatchString(value) {
		return fmt.Errorf("%w: adresse invalide : elle ne peut pas ressembler à un identifiant", domain.ErrInvalid)
	}

	return nil
}

// slugSibling is a node sharing the address scope of the node being written.
type slugSibling struct {
	ID   string
	Slug string
}

// slugTaken tells whether slug already addresses another sibling, by its slug
// or by its identifier (the fallback segment of a sibling without slug).
func slugTaken(slug, selfID string, siblings []slugSibling) bool {
	if slug == "" {
		return false
	}

	for _, sibling := range siblings {
		if sibling.ID == selfID {
			continue
		}

		if sibling.Slug == slug || sibling.ID == slug {
			return true
		}
	}

	return false
}

func slugConflict(slug string) error {
	return fmt.Errorf("%w: l'adresse « %s » est déjà utilisée à ce niveau", domain.ErrInvalid, slug)
}

// spaceSlugSiblings lists the active spaces of the owner: space slugs are unique per owner.
func (s *OrganizationService) spaceSlugSiblings(ctx context.Context, owner string) ([]slugSibling, error) {
	active := false

	spaces, err := s.hierarchy.ListSpaces(ctx, owner, OrganizationFilter{Archived: &active})
	if err != nil {
		return nil, err
	}

	out := make([]slugSibling, 0, len(spaces))
	for _, space := range spaces {
		out = append(out, slugSibling{ID: space.ID, Slug: space.Slug})
	}

	return out, nil
}

// folderSlugSiblings lists the active folders of a space: folder slugs are unique per space.
func (s *OrganizationService) folderSlugSiblings(ctx context.Context, owner, spaceID string) ([]slugSibling, error) {
	active := false

	folders, err := s.hierarchy.ListFolders(ctx, owner, OrganizationFilter{Archived: &active})
	if err != nil {
		return nil, err
	}

	out := make([]slugSibling, 0, len(folders))
	for _, folder := range folders {
		if folder.SpaceID == spaceID {
			out = append(out, slugSibling{ID: folder.ID, Slug: folder.Slug})
		}
	}

	return out, nil
}

// listSlugSiblings lists the active lists sharing the parent of a list: the
// folder when there is one, otherwise the lists placed directly in the space.
func (s *OrganizationService) listSlugSiblings(
	ctx context.Context,
	owner, spaceID, folderID string,
) ([]slugSibling, error) {
	active := false

	lists, err := s.repository.ListOrganizationLists(ctx, owner, OrganizationFilter{Archived: &active})
	if err != nil {
		return nil, err
	}

	out := make([]slugSibling, 0, len(lists))
	for _, list := range lists {
		if list.SpaceID == spaceID && list.FolderID == folderID {
			out = append(out, slugSibling{ID: list.ID, Slug: list.Slug})
		}
	}

	return out, nil
}

func (s *OrganizationService) requireFreeSpaceSlug(ctx context.Context, space Space) error {
	if space.Slug == "" {
		return nil
	}

	siblings, err := s.spaceSlugSiblings(ctx, space.OwnerID)
	if err != nil {
		return err
	}

	if slugTaken(space.Slug, space.ID, siblings) {
		return slugConflict(space.Slug)
	}

	return nil
}

func (s *OrganizationService) requireFreeFolderSlug(ctx context.Context, folder Folder) error {
	if folder.Slug == "" {
		return nil
	}

	siblings, err := s.folderSlugSiblings(ctx, folder.OwnerID, folder.SpaceID)
	if err != nil {
		return err
	}

	if slugTaken(folder.Slug, folder.ID, siblings) {
		return slugConflict(folder.Slug)
	}

	return nil
}

func (s *OrganizationService) requireFreeListSlug(ctx context.Context, list OrganizationList) error {
	if list.Slug == "" {
		return nil
	}

	siblings, err := s.listSlugSiblings(ctx, list.OwnerID, list.SpaceID, list.FolderID)
	if err != nil {
		return err
	}

	if slugTaken(list.Slug, list.ID, siblings) {
		return slugConflict(list.Slug)
	}

	return nil
}
