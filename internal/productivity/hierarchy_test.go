package productivity

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

// hierarchyMemory adds the space and folder ports to the in-memory organization store.
type hierarchyMemory struct {
	*organizationMemory
	spaces  map[string]Space
	folders map[string]Folder
}

func newHierarchyService() (*OrganizationService, *hierarchyMemory) {
	repo := &hierarchyMemory{
		organizationMemory: &organizationMemory{
			lists: map[string]OrganizationList{}, items: map[string]Item{}, fields: map[string]FieldDefinition{},
		},
		spaces: map[string]Space{}, folders: map[string]Folder{},
	}

	return NewOrganizationService(repo, organizationTestClock{}), repo
}

func (m *hierarchyMemory) CreateSpace(_ context.Context, v Space) error {
	m.spaces[v.ID] = v

	return nil
}

func (m *hierarchyMemory) GetSpace(_ context.Context, owner, id string) (Space, error) {
	v, ok := m.spaces[id]
	if !ok || v.OwnerID != owner {
		return Space{}, domain.ErrNotFound
	}

	return v, nil
}

func (m *hierarchyMemory) ListSpaces(_ context.Context, owner string, f OrganizationFilter) ([]Space, error) {
	out := []Space{}

	for _, v := range m.spaces {
		if v.OwnerID == owner && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Order < out[j].Order || out[i].ID < out[j].ID })

	return out, nil
}

func (m *hierarchyMemory) UpdateSpace(_ context.Context, v Space) error {
	if current, ok := m.spaces[v.ID]; !ok || current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	m.spaces[v.ID] = v

	return nil
}

func (m *hierarchyMemory) CreateFolder(_ context.Context, v Folder) error {
	m.folders[v.ID] = v

	return nil
}

func (m *hierarchyMemory) GetFolder(_ context.Context, owner, id string) (Folder, error) {
	v, ok := m.folders[id]
	if !ok || v.OwnerID != owner {
		return Folder{}, domain.ErrNotFound
	}

	return v, nil
}

func (m *hierarchyMemory) ListFolders(_ context.Context, owner string, f OrganizationFilter) ([]Folder, error) {
	out := []Folder{}

	for _, v := range m.folders {
		if v.OwnerID == owner && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (m *hierarchyMemory) UpdateFolder(_ context.Context, v Folder) error {
	if current, ok := m.folders[v.ID]; !ok || current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	m.folders[v.ID] = v

	return nil
}

func (m *hierarchyMemory) MoveFolder(ctx context.Context, v Folder) error {
	return m.UpdateFolder(ctx, v)
}

func (m *hierarchyMemory) MoveFolderWithLists(ctx context.Context, folder Folder) error {
	if err := m.UpdateFolder(ctx, folder); err != nil {
		return err
	}

	for id, current := range m.lists {
		if current.OwnerID == folder.OwnerID && current.FolderID == folder.ID {
			current.SpaceID = folder.SpaceID
			current.Version++
			m.lists[id] = current
		}
	}

	return nil
}

func TestMoveFolderRequiresCurrentVersionAndActiveOwnedSpace(t *testing.T) {
	service, repo := newHierarchyService()
	source := mustSpace(t, service, "Source")
	target := mustSpace(t, service, "Target")

	folder, err := service.CreateFolder(context.Background(), "owner", Folder{
		SpaceID: source.ID, Name: "Dossier",
	})
	if err != nil {
		t.Fatal(err)
	}

	child, err := service.CreateList(context.Background(), "owner", OrganizationList{
		SpaceID:  source.ID,
		FolderID: folder.ID,
		Name:     "Liste enfant",
	})
	if err != nil {
		t.Fatal(err)
	}

	moved, err := service.MoveFolder(context.Background(), "owner", folder.ID, target.ID, 3, folder.Version)
	if err != nil {
		t.Fatal(err)
	}

	if moved.SpaceID != target.ID || moved.Order != 3 || moved.Version != folder.Version+1 {
		t.Fatalf("move result = %#v", moved)
	}

	if got := repo.lists[child.ID]; got.SpaceID != target.ID || got.Version != child.Version+1 {
		t.Fatalf("child list was not moved atomically: %#v", got)
	}

	if _, err = service.MoveFolder(
		context.Background(),
		"owner",
		folder.ID,
		source.ID,
		1,
		folder.Version,
	); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("stale move error = %v, want conflict", err)
	}

	if _, err = service.MoveFolder(
		context.Background(),
		"owner",
		folder.ID,
		"other-owner-space",
		1,
		moved.Version,
	); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("foreign destination error = %v, want not found", err)
	}
}

func mustSpace(t *testing.T, s *OrganizationService, name string) Space {
	t.Helper()

	space, err := s.CreateSpace(context.Background(), "owner", Space{Name: name})
	if err != nil {
		t.Fatal(err)
	}

	return space
}

func mustFolder(t *testing.T, s *OrganizationService, spaceID, name string) Folder {
	t.Helper()

	folder, err := s.CreateFolder(context.Background(), "owner", Folder{SpaceID: spaceID, Name: name})
	if err != nil {
		t.Fatal(err)
	}

	return folder
}

func mustList(t *testing.T, s *OrganizationService, list OrganizationList) OrganizationList {
	t.Helper()

	if list.Name == "" {
		list.Name = "Liste"
	}

	created, err := s.CreateList(context.Background(), "owner", list)
	if err != nil {
		t.Fatal(err)
	}

	return created
}

func TestSpaceAndFolderValidation(t *testing.T) {
	service, _ := newHierarchyService()
	ctx := context.Background()

	invalid := map[string]Space{
		"empty name":     {Name: " "},
		"name too long":  {Name: strings.Repeat("a", maxHierarchyNameLength+1)},
		"invalid icon":   {Name: "Home", Icon: "Star !"},
		"invalid color":  {Name: "Home", Color: "rouge vif"},
		"raw hex color":  {Name: "Home", Color: "#12345"},
		"negative order": {Name: "Home", Order: -1},
		"oversized description": {
			Name: "Home", Description: strings.Repeat("d", maxHierarchyDescriptionLength+1),
		},
	}
	for name, space := range invalid {
		t.Run(name, func(t *testing.T) {
			if _, err := service.CreateSpace(ctx, "owner", space); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}

	space, err := service.CreateSpace(ctx, "owner", Space{Name: "  Dev Hello asso ", Icon: "target", Color: "#aabbcc"})
	if err != nil || space.Name != "Dev Hello asso" || space.Version != 1 || space.ID == "" {
		t.Fatalf("valid space was refused or normalized incorrectly: %+v, %v", space, err)
	}

	if _, err = service.CreateFolder(
		ctx,
		"owner",
		Folder{SpaceID: space.ID, Name: ""},
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("folder without a name was accepted: %v", err)
	}
}

func TestFolderRequiresAnActiveSpaceOfTheSameOwner(t *testing.T) {
	service, _ := newHierarchyService()
	ctx := context.Background()
	space := mustSpace(t, service, "Home")

	if _, err := service.CreateFolder(
		ctx,
		"intrus",
		Folder{SpaceID: space.ID, Name: "Vol"},
	); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("folder was created in another owner’s space: %v", err)
	}

	if _, err := service.CreateFolder(
		ctx,
		"owner",
		Folder{SpaceID: "absent", Name: "X"},
	); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("unknown space was accepted: %v", err)
	}

	if _, err := service.ArchiveSpace(ctx, "owner", space.ID, 1, false); err != nil {
		t.Fatal(err)
	}

	if _, err := service.CreateFolder(
		ctx,
		"owner",
		Folder{SpaceID: space.ID, Name: "X"},
	); !errors.Is(
		err,
		domain.ErrArchived,
	) {
		t.Fatalf("folder was created in an archived space: %v", err)
	}
}

func TestUpdateSpaceUsesOptimisticVersionAndKeepsProvenance(t *testing.T) {
	service, repo := newHierarchyService()
	ctx := context.Background()
	space := mustSpace(t, service, "Home")
	repo.spaces[space.ID] = withProvenance(space, "default_migration:v15")

	updated, err := service.UpdateSpace(ctx, Space{
		ID: space.ID, OwnerID: "owner", Name: "Ma maison", Icon: "home", Color: "green", Order: 3, Version: 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if updated.Version != 2 || updated.Name != "Ma maison" || updated.Order != 3 ||
		updated.Provenance != "default_migration:v15" || !updated.CreatedAt.Equal(space.CreatedAt) {
		t.Fatalf("unexpected updated space: %+v", updated)
	}

	if _, err = service.UpdateSpace(
		ctx,
		Space{ID: space.ID, OwnerID: "owner", Name: "Stale", Version: 1},
	); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("stale version was accepted: %v", err)
	}
}

func withProvenance(space Space, provenance string) Space {
	space.Provenance = provenance

	return space
}

func TestUpdateFolderCannotChangeItsSpace(t *testing.T) {
	service, _ := newHierarchyService()
	ctx := context.Background()
	home := mustSpace(t, service, "Home")
	other := mustSpace(t, service, "Dev Hello asso")
	folder := mustFolder(t, service, home.ID, "Achats")

	updated, err := service.UpdateFolder(ctx, Folder{
		ID: folder.ID, OwnerID: "owner", SpaceID: other.ID, Name: "Courses", Version: 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if updated.SpaceID != home.ID || updated.Name != "Courses" || updated.Version != 2 {
		t.Fatalf("folder moved to another space or was not renamed: %+v", updated)
	}
}

func TestArchiveSpaceAndFolderKeepsDescendantsActiveAndRestorableIndependently(t *testing.T) {
	service, _ := newHierarchyService()
	ctx := context.Background()
	space := mustSpace(t, service, "Home")
	folder := mustFolder(t, service, space.ID, "Achats")
	list := mustList(t, service, OrganizationList{Name: "Courses", SpaceID: space.ID, FolderID: folder.ID})

	folder, err := service.ArchiveFolder(ctx, "owner", folder.ID, 1, false)
	if err != nil || !folder.IsArchived() {
		t.Fatalf("non-empty folder was not logically archived: %+v, %v", folder, err)
	}

	space, err = service.ArchiveSpace(ctx, "owner", space.ID, 1, false)
	if err != nil || !space.IsArchived() {
		t.Fatalf("non-empty space was not logically archived: %+v, %v", space, err)
	}

	active := false

	folders, err := service.ListFolders(ctx, "owner", OrganizationFilter{Archived: &active})
	if err != nil || len(folders) != 0 {
		t.Fatalf("archived folder is still active: %+v, %v", folders, err)
	}

	archived := true

	folders, err = service.ListFolders(ctx, "owner", OrganizationFilter{Archived: &archived})
	if err != nil || len(folders) != 1 || folders[0].ID != folder.ID {
		t.Fatalf("dossier absent des archives: %+v, %v", folders, err)
	}

	lists, err := service.ListLists(ctx, "owner", OrganizationFilter{Archived: &active})
	if err != nil || len(lists) != 1 || lists[0].ID != list.ID || lists[0].IsArchived() {
		t.Fatalf("descendant list changed during cascade: %+v, %v", lists, err)
	}

	space, err = service.ArchiveSpace(ctx, "owner", space.ID, space.Version, true)
	if err != nil || space.IsArchived() {
		t.Fatalf("space was not restored: %+v, %v", space, err)
	}

	folder, err = service.ArchiveFolder(ctx, "owner", folder.ID, folder.Version, true)
	if err != nil || folder.IsArchived() {
		t.Fatalf("folder was not restored: %+v, %v", folder, err)
	}

	lists, err = service.ListLists(ctx, "owner", OrganizationFilter{Archived: &active})
	if err != nil || len(lists) != 1 || lists[0].ID != list.ID || lists[0].IsArchived() {
		t.Fatalf("restoring the parent changed the descendant list: %+v, %v", lists, err)
	}
}

func TestArchiveRejectsStaleVersion(t *testing.T) {
	service, _ := newHierarchyService()
	space := mustSpace(t, service, "Home")

	if _, err := service.ArchiveSpace(
		context.Background(),
		"owner",
		space.ID,
		9,
		false,
	); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("stale version was accepted: %v", err)
	}
}

func TestCreateListWithoutSpaceUsesTheFirstActiveSpaceAndCreatesHomeOnce(t *testing.T) {
	service, repo := newHierarchyService()

	first := mustList(t, service, OrganizationList{Name: "First"})
	if len(repo.spaces) != 1 {
		t.Fatalf("espaces = %d, want 1", len(repo.spaces))
	}

	home := repo.spaces[first.SpaceID]
	if home.Name != DefaultSpaceName || first.SpaceID == "" || first.FolderID != "" ||
		first.Domain != "follow_up_list" {
		t.Fatalf("unexpected default list or space: list=%+v space=%+v", first, home)
	}

	second := mustList(t, service, OrganizationList{Name: "Seconde"})
	if len(repo.spaces) != 1 || second.SpaceID != first.SpaceID {
		t.Fatalf("a second space was created: %d", len(repo.spaces))
	}

	later, err := service.CreateSpace(context.Background(), "owner", Space{Name: "Dev Hello asso", Order: 5})
	if err != nil {
		t.Fatal(err)
	}

	third := mustList(t, service, OrganizationList{Name: "Third"})
	if third.SpaceID != first.SpaceID || third.SpaceID == later.ID {
		t.Fatalf("la liste sans espace doit aller dans l'espace de plus petit rang: %+v", third)
	}
}

func TestCreateListInAFolderInheritsItsSpaceAndRejectsMismatches(t *testing.T) {
	service, _ := newHierarchyService()
	ctx := context.Background()
	home := mustSpace(t, service, "Home")
	work := mustSpace(t, service, "Dev Hello asso")
	folder := mustFolder(t, service, home.ID, "Achats")

	list := mustList(t, service, OrganizationList{FolderID: folder.ID})
	if list.SpaceID != home.ID || list.FolderID != folder.ID {
		t.Fatalf("la liste n'a pas suivi son dossier: %+v", list)
	}

	_, err := service.CreateList(
		ctx,
		"owner",
		OrganizationList{Name: "Misplaced", SpaceID: work.ID, FolderID: folder.ID},
	)
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("folder from another space was accepted: %v", err)
	}

	if _, err = service.CreateList(
		ctx,
		"owner",
		OrganizationList{Name: "Absente", SpaceID: "absent"},
	); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("unknown space was accepted: %v", err)
	}
}

func TestMoveListChangesPlaceAndRankOnly(t *testing.T) {
	service, _ := newHierarchyService()
	ctx := context.Background()
	home := mustSpace(t, service, "Home")
	work := mustSpace(t, service, "Dev Hello asso")
	folder := mustFolder(t, service, work.ID, "Sprints")
	list := mustList(t, service, OrganizationList{Name: "Courses", SpaceID: home.ID})

	moved, err := service.MoveList(ctx, "owner", list.ID, 1, "", folder.ID, 4)
	if err != nil {
		t.Fatal(err)
	}

	if moved.SpaceID != work.ID || moved.FolderID != folder.ID || moved.Order != 4 || moved.Version != 2 ||
		moved.Name != "Courses" {
		t.Fatalf("unexpected moved list: %+v", moved)
	}

	root, err := service.MoveList(ctx, "owner", list.ID, 2, work.ID, "", 1)
	if err != nil || root.FolderID != "" || root.SpaceID != work.ID {
		t.Fatalf("return to the space root: %+v, %v", root, err)
	}

	if _, err = service.MoveList(ctx, "owner", list.ID, 1, home.ID, "", 0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale version was accepted: %v", err)
	}

	if _, err = service.MoveList(ctx, "owner", list.ID, 3, "", "", 0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("missing destination was accepted: %v", err)
	}

	if _, err = service.MoveList(ctx, "owner", list.ID, 3, home.ID, folder.ID, 0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("folder incompatible with the space was accepted: %v", err)
	}

	if _, err = service.MoveList(ctx, "intrus", list.ID, 3, home.ID, "", 0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("list belonging to another owner was moved: %v", err)
	}

	archived, err := service.ArchiveList(ctx, "owner", list.ID, 3, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.MoveList(
		ctx,
		"owner",
		list.ID,
		archived.Version,
		home.ID,
		"",
		0,
	); !errors.Is(
		err,
		domain.ErrArchived,
	) {
		t.Fatalf("archived list was moved: %v", err)
	}
}

func TestUpdateListKeepsItsPlaceAndTheDomainOfSystemLists(t *testing.T) {
	service, repo := newHierarchyService()
	ctx := context.Background()
	home := mustSpace(t, service, "Home")
	folder := mustFolder(t, service, home.ID, "Achats")
	repo.lists["achats"] = OrganizationList{
		ID: "achats", OwnerID: "owner", Name: "Achats", Domain: "purchases", Visibility: VisibilityPrivate,
		SpaceID: home.ID, FolderID: folder.ID, Order: 2, Version: 1,
	}

	renamed, err := service.UpdateList(ctx, OrganizationList{
		ID: "achats", OwnerID: "owner", Name: "Mes achats", Domain: "quotes", Visibility: VisibilityPrivate,
		SpaceID: "ailleurs", FolderID: "", Order: 9, Version: 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if renamed.Name != "Mes achats" || renamed.Domain != "purchases" ||
		renamed.SpaceID != home.ID || renamed.FolderID != folder.ID || renamed.Order != 2 {
		t.Fatalf("the update moved the canonical list or changed its domain: %+v", renamed)
	}
}

func TestHierarchyIsUnavailableWithoutItsRepository(t *testing.T) {
	service := NewOrganizationService(&organizationMemory{
		lists: map[string]OrganizationList{}, items: map[string]Item{}, fields: map[string]FieldDefinition{},
	}, organizationTestClock{})

	if _, err := service.CreateSpace(
		context.Background(),
		"owner",
		Space{Name: "X"},
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("space was created without a repository: %v", err)
	}

	list, err := service.CreateList(context.Background(), "owner", OrganizationList{Name: "No hierarchy"})
	if err != nil || list.SpaceID != "" {
		t.Fatalf("a list without a hierarchy must remain possible: %+v, %v", list, err)
	}

	if _, err = service.CreateList(
		context.Background(), "owner", OrganizationList{Name: "Placed", SpaceID: "x"},
	); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("placement without a hierarchy was accepted: %v", err)
	}
}
