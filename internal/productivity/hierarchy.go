package productivity

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/domain"
)

const (
	// DefaultSpaceName is the generic workspace created for an owner who has none yet.
	DefaultSpaceName = "Espace de travail"

	maxHierarchyNameLength        = 80
	maxHierarchyDescriptionLength = 500
	maxHierarchyOrder             = 10000
)

var (
	hierarchyIconPattern  = regexp.MustCompile(`^[a-z0-9-]*$`)
	hierarchyColorPattern = regexp.MustCompile(`^(#[0-9a-fA-F]{6}|[a-z-]{1,20})?$`)
)

// Space is the top level of the hierarchy: a broad area of work.
type Space struct {
	ID      string
	OwnerID string
	// Slug is the optional readable address segment of the space.
	// Empty means the address uses the identifier.
	Slug string
	// SlugSet tells an update to apply Slug (possibly empty); otherwise the current slug stays.
	SlugSet      bool `json:"-"`
	Name         string
	Description  string
	Icon         string
	Color        string
	Order        int
	ItemOpenMode ItemOpenMode
	Provenance   string
	Version      uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Folder groups lists of one space by category.
type Folder struct {
	ID      string
	OwnerID string
	SpaceID string
	// Slug is the optional readable address segment of the folder, unique in its space.
	Slug       string
	SlugSet    bool `json:"-"`
	Name       string
	Icon       string
	Color      string
	Order      int
	Provenance string
	Version    uint64
	domain.Archive
	CreatedAt time.Time
	UpdatedAt time.Time
}

type HierarchyRepository interface {
	CreateSpace(context.Context, Space) error
	GetSpace(context.Context, string, string) (Space, error)
	ListSpaces(context.Context, string, OrganizationFilter) ([]Space, error)
	UpdateSpace(context.Context, Space) error
	CreateFolder(context.Context, Folder) error
	GetFolder(context.Context, string, string) (Folder, error)
	ListFolders(context.Context, string, OrganizationFilter) ([]Folder, error)
	UpdateFolder(context.Context, Folder) error
	MoveFolder(context.Context, Folder) error
}

// AtomicFolderMover moves a folder and every list it contains in one
// persistence operation. Repositories without this capability retain the
// legacy single-folder behavior, but must not be used for cross-space moves.
type AtomicFolderMover interface {
	MoveFolderWithLists(context.Context, Folder) error
}

func validateHierarchyPresentation(name, description, icon, color string, order int) error {
	if err := domain.RequireText("name", name); err != nil {
		return err
	}

	if strings.TrimSpace(name) != name || len(name) > maxHierarchyNameLength {
		return fmt.Errorf("%w: nom invalide (80 caractères au plus, sans espace en bordure)", domain.ErrInvalid)
	}

	if len(description) > maxHierarchyDescriptionLength {
		return fmt.Errorf("%w: description trop longue", domain.ErrInvalid)
	}

	if len(icon) > maxViewIconLength || !hierarchyIconPattern.MatchString(icon) {
		return fmt.Errorf("%w: icône invalide", domain.ErrInvalid)
	}

	if !hierarchyColorPattern.MatchString(color) {
		return fmt.Errorf("%w: couleur invalide", domain.ErrInvalid)
	}

	if order < 0 || order > maxHierarchyOrder {
		return fmt.Errorf("%w: ordre invalide", domain.ErrInvalid)
	}

	return nil
}

func (s Space) Validate() error {
	if err := validateOwner(s.OwnerID); err != nil {
		return err
	}

	if err := validateHierarchyPresentation(s.Name, s.Description, s.Icon, s.Color, s.Order); err != nil {
		return err
	}

	if !validItemOpenMode(NormalizeItemOpenMode(s.ItemOpenMode)) {
		return fmt.Errorf("%w: mode d'ouverture d'item invalide", domain.ErrInvalid)
	}

	if err := ValidateSlug(s.Slug); err != nil {
		return err
	}

	if s.Version == 0 {
		return fmt.Errorf("%w: version invalide", domain.ErrInvalid)
	}

	return nil
}

func (f Folder) Validate() error {
	if err := validateOwner(f.OwnerID); err != nil {
		return err
	}

	if strings.TrimSpace(f.SpaceID) == "" {
		return fmt.Errorf("%w: espace requis", domain.ErrInvalid)
	}

	if err := validateHierarchyPresentation(f.Name, "", f.Icon, f.Color, f.Order); err != nil {
		return err
	}

	if err := ValidateSlug(f.Slug); err != nil {
		return err
	}

	if f.Version == 0 {
		return fmt.Errorf("%w: version invalide", domain.ErrInvalid)
	}

	return nil
}

func (s *OrganizationService) hierarchyRepository() (HierarchyRepository, error) {
	if s.hierarchy == nil {
		return nil, fmt.Errorf("%w: hiérarchie indisponible", domain.ErrInvalid)
	}

	return s.hierarchy, nil
}

func (s *OrganizationService) CreateSpace(ctx context.Context, owner string, space Space) (Space, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return Space{}, err
	}

	now := s.clock.Now().UTC()
	space.ID, space.OwnerID, space.Version = uuid.NewV7().String(), owner, 1
	space.Name = strings.TrimSpace(space.Name)
	space.ItemOpenMode = NormalizeItemOpenMode(space.ItemOpenMode)
	space.Slug, space.SlugSet = NormalizeSlug(space.Slug), false
	space.CreatedAt, space.UpdatedAt = now, now

	if err = space.Validate(); err != nil {
		return Space{}, err
	}

	if err = s.requireFreeSpaceSlug(ctx, space); err != nil {
		return Space{}, err
	}

	return space, repo.CreateSpace(ctx, space)
}

func (s *OrganizationService) GetSpace(ctx context.Context, owner, id string) (Space, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return Space{}, err
	}

	return repo.GetSpace(ctx, owner, id)
}

func (s *OrganizationService) ListSpaces(ctx context.Context, owner string, f OrganizationFilter) ([]Space, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return nil, err
	}

	return repo.ListSpaces(ctx, owner, f)
}

// UpdateSpace replaces the editable attributes; provenance and creation date stay.
func (s *OrganizationService) UpdateSpace(ctx context.Context, space Space) (Space, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return Space{}, err
	}

	cur, err := repo.GetSpace(ctx, space.OwnerID, space.ID)
	if err != nil {
		return Space{}, err
	}

	if cur.IsArchived() {
		return Space{}, domain.ErrArchived
	}

	if cur.Version != space.Version {
		return Space{}, domain.ErrConflict
	}

	space.Name = strings.TrimSpace(space.Name)
	if space.ItemOpenMode == "" {
		space.ItemOpenMode = NormalizeItemOpenMode(cur.ItemOpenMode)
	}

	if space.SlugSet {
		space.Slug = NormalizeSlug(space.Slug)
	} else {
		space.Slug = cur.Slug
	}

	space.SlugSet = false
	space.Version++
	space.Provenance, space.CreatedAt, space.Archive = cur.Provenance, cur.CreatedAt, cur.Archive
	space.UpdatedAt = s.clock.Now().UTC()

	if err = space.Validate(); err != nil {
		return Space{}, err
	}

	if space.Slug != cur.Slug {
		if err = s.requireFreeSpaceSlug(ctx, space); err != nil {
			return Space{}, err
		}
	}

	return space, repo.UpdateSpace(ctx, space)
}

// ArchiveSpace archives only the space. Its folders, lists and items remain
// active and can be found through search or the archive navigation.
func (s *OrganizationService) ArchiveSpace(
	ctx context.Context,
	owner, id string,
	version uint64,
	restore bool,
) (Space, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return Space{}, err
	}

	space, err := repo.GetSpace(ctx, owner, id)
	if err != nil {
		return Space{}, err
	}

	if space.Version != version {
		return Space{}, domain.ErrConflict
	}

	if restore {
		err = space.Restore()
	} else {
		err = space.ArchiveAt(s.clock.Now())
	}

	if err != nil {
		return Space{}, err
	}

	space.Version++
	space.UpdatedAt = s.clock.Now().UTC()

	return space, repo.UpdateSpace(ctx, space)
}

func (s *OrganizationService) CreateFolder(ctx context.Context, owner string, folder Folder) (Folder, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return Folder{}, err
	}

	if err = s.requireActiveSpace(ctx, owner, folder.SpaceID); err != nil {
		return Folder{}, err
	}

	now := s.clock.Now().UTC()
	folder.ID, folder.OwnerID, folder.Version = uuid.NewV7().String(), owner, 1
	folder.Name = strings.TrimSpace(folder.Name)
	folder.Slug, folder.SlugSet = NormalizeSlug(folder.Slug), false
	folder.CreatedAt, folder.UpdatedAt = now, now

	if err = folder.Validate(); err != nil {
		return Folder{}, err
	}

	if err = s.requireFreeFolderSlug(ctx, folder); err != nil {
		return Folder{}, err
	}

	return folder, repo.CreateFolder(ctx, folder)
}

func (s *OrganizationService) GetFolder(ctx context.Context, owner, id string) (Folder, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return Folder{}, err
	}

	return repo.GetFolder(ctx, owner, id)
}

func (s *OrganizationService) ListFolders(ctx context.Context, owner string, f OrganizationFilter) ([]Folder, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return nil, err
	}

	return repo.ListFolders(ctx, owner, f)
}

func (s *OrganizationService) UpdateFolder(ctx context.Context, folder Folder) (Folder, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return Folder{}, err
	}

	cur, err := repo.GetFolder(ctx, folder.OwnerID, folder.ID)
	if err != nil {
		return Folder{}, err
	}

	if cur.IsArchived() {
		return Folder{}, domain.ErrArchived
	}

	if cur.Version != folder.Version {
		return Folder{}, domain.ErrConflict
	}

	folder.Name = strings.TrimSpace(folder.Name)
	if folder.SlugSet {
		folder.Slug = NormalizeSlug(folder.Slug)
	} else {
		folder.Slug = cur.Slug
	}

	folder.SlugSet = false
	folder.Version++
	folder.SpaceID, folder.Provenance = cur.SpaceID, cur.Provenance
	folder.CreatedAt, folder.Archive = cur.CreatedAt, cur.Archive
	folder.UpdatedAt = s.clock.Now().UTC()

	if err = folder.Validate(); err != nil {
		return Folder{}, err
	}

	if folder.Slug != cur.Slug {
		if err = s.requireFreeFolderSlug(ctx, folder); err != nil {
			return Folder{}, err
		}
	}

	return folder, repo.UpdateFolder(ctx, folder)
}

func (s *OrganizationService) MoveFolder(
	ctx context.Context, owner, id, spaceID string, order int, version uint64,
) (Folder, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return Folder{}, err
	}

	folder, err := repo.GetFolder(ctx, owner, id)
	if err != nil {
		return Folder{}, err
	}

	if folder.IsArchived() {
		return Folder{}, domain.ErrArchived
	}

	if folder.Version != version {
		return Folder{}, domain.ErrConflict
	}

	space, err := repo.GetSpace(ctx, owner, spaceID)
	if err != nil {
		return Folder{}, err
	}

	if space.IsArchived() {
		return Folder{}, domain.ErrArchived
	}

	originalSpaceID := folder.SpaceID
	folder.SpaceID, folder.Order, folder.Version = spaceID, order, folder.Version+1

	// A slug already used in the destination space is dropped: the folder is
	// then addressed by its identifier instead of shadowing its new sibling.
	if originalSpaceID != spaceID && folder.Slug != "" {
		if s.requireFreeFolderSlug(ctx, folder) != nil {
			folder.Slug = ""
		}
	}

	folder.UpdatedAt = s.clock.Now().UTC()
	if err = folder.Validate(); err != nil {
		return Folder{}, err
	}

	atomic, ok := s.repository.(AtomicFolderMover)
	if !ok {
		if originalSpaceID != spaceID {
			return Folder{}, fmt.Errorf(
				"%w: déplacement inter-espace indisponible sans transaction",
				domain.ErrInvalid,
			)
		}

		return folder, repo.MoveFolder(ctx, folder)
	}

	return folder, atomic.MoveFolderWithLists(ctx, folder)
}

func (s *OrganizationService) ArchiveFolder(
	ctx context.Context,
	owner, id string,
	version uint64,
	restore bool,
) (Folder, error) {
	repo, err := s.hierarchyRepository()
	if err != nil {
		return Folder{}, err
	}

	folder, err := repo.GetFolder(ctx, owner, id)
	if err != nil {
		return Folder{}, err
	}

	if folder.Version != version {
		return Folder{}, domain.ErrConflict
	}

	if restore {
		err = folder.Restore()
	} else {
		err = folder.ArchiveAt(s.clock.Now())
	}

	if err != nil {
		return Folder{}, err
	}

	folder.Version++
	folder.UpdatedAt = s.clock.Now().UTC()

	return folder, repo.UpdateFolder(ctx, folder)
}

func (s *OrganizationService) requireActiveSpace(ctx context.Context, owner, id string) error {
	space, err := s.hierarchy.GetSpace(ctx, owner, id)
	if err != nil {
		return err
	}

	if space.IsArchived() {
		return fmt.Errorf("%w: l'espace est archivé", domain.ErrArchived)
	}

	return nil
}

// resolvePlacement validates the space and folder of a list. An empty space
// selects the first active one, creating a default workspace for an owner who has none.
func (s *OrganizationService) resolvePlacement(
	ctx context.Context,
	owner, spaceID, folderID string,
) (string, string, error) {
	if s.hierarchy == nil {
		if spaceID != "" || folderID != "" {
			return "", "", fmt.Errorf("%w: hiérarchie indisponible", domain.ErrInvalid)
		}

		return "", "", nil
	}

	if spaceID == "" && folderID != "" {
		folder, err := s.hierarchy.GetFolder(ctx, owner, folderID)
		if err != nil {
			return "", "", err
		}

		spaceID = folder.SpaceID
	}

	if spaceID == "" {
		first, err := s.firstOrDefaultSpace(ctx, owner)
		if err != nil {
			return "", "", err
		}

		spaceID = first.ID
	}

	if err := s.requireActiveSpace(ctx, owner, spaceID); err != nil {
		return "", "", err
	}

	if folderID == "" {
		return spaceID, "", nil
	}

	folder, err := s.hierarchy.GetFolder(ctx, owner, folderID)
	if err != nil {
		return "", "", err
	}

	if folder.IsArchived() {
		return "", "", fmt.Errorf("%w: le dossier est archivé", domain.ErrArchived)
	}

	if folder.SpaceID != spaceID {
		return "", "", fmt.Errorf("%w: le dossier n'appartient pas à cet espace", domain.ErrInvalid)
	}

	return spaceID, folderID, nil
}

func (s *OrganizationService) firstOrDefaultSpace(ctx context.Context, owner string) (Space, error) {
	active := false

	spaces, err := s.hierarchy.ListSpaces(ctx, owner, OrganizationFilter{Archived: &active})
	if err != nil {
		return Space{}, err
	}

	var first *Space

	for i := range spaces {
		if first == nil || spaces[i].Order < first.Order {
			first = &spaces[i]
		}
	}

	if first != nil {
		return *first, nil
	}

	return s.CreateSpace(
		ctx, owner, Space{Name: DefaultSpaceName, Icon: "layout-grid", Provenance: "default_space"},
	)
}

// MoveList changes the place and rank of a list without touching its content.
func (s *OrganizationService) MoveList(
	ctx context.Context,
	owner, id string,
	version uint64,
	spaceID, folderID string,
	order int,
) (OrganizationList, error) {
	list, err := s.repository.GetOrganizationList(ctx, owner, id)
	if err != nil {
		return OrganizationList{}, err
	}

	if list.IsArchived() {
		return OrganizationList{}, domain.ErrArchived
	}

	if list.Version != version {
		return OrganizationList{}, domain.ErrConflict
	}

	if spaceID == "" && folderID == "" {
		return OrganizationList{}, fmt.Errorf("%w: espace ou dossier de destination requis", domain.ErrInvalid)
	}

	list.SpaceID, list.FolderID, err = s.resolvePlacement(ctx, owner, spaceID, folderID)
	if err != nil {
		return OrganizationList{}, err
	}

	list.Order = order
	list.Version++
	list.UpdatedAt = s.clock.Now().UTC()

	// A slug already used by the new siblings is dropped: the list is then
	// addressed by its identifier instead of shadowing another list.
	if list.Slug != "" && s.requireFreeListSlug(ctx, list) != nil {
		list.Slug = ""
	}

	if err = list.Validate(); err != nil {
		return OrganizationList{}, err
	}

	return list, s.repository.UpdateOrganizationList(ctx, list)
}
