package productivity

import (
	"context"
	"errors"
	"testing"

	"girdra.dev/girdra/internal/domain"
)

func TestValidateSlug(t *testing.T) {
	valid := []string{"", "maison", "dev-girdra", "2026", "a-b-c-1"}
	for _, value := range valid {
		if err := ValidateSlug(value); err != nil {
			t.Errorf("ValidateSlug(%q) = %v, want nil", value, err)
		}
	}

	invalid := []string{
		"Maison", "dev girdra", "-maison", "maison-", "dev--girdra", "été", "a/b", "a_b",
		"01a2268e-5113-7355-99fe-5f78b4c04037",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
	for _, value := range invalid {
		if err := ValidateSlug(value); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("ValidateSlug(%q) = %v, want invalid", value, err)
		}
	}

	if got := NormalizeSlug("  Maison "); got != "maison" {
		t.Fatalf("NormalizeSlug = %q, want maison", got)
	}
}

func TestSpaceSlugIsOptionalUniqueAndKeptOnUpdate(t *testing.T) {
	service, _ := newHierarchyService()
	ctx := context.Background()

	plain := mustSpace(t, service, "Sans adresse")
	if plain.Slug != "" {
		t.Fatalf("slug = %q, want empty: the address falls back to the id", plain.Slug)
	}

	girdra, err := service.CreateSpace(ctx, "owner", Space{Name: "Maison", Slug: " Maison "})
	if err != nil || girdra.Slug != "maison" {
		t.Fatalf("create = %+v, %v; want normalized slug", girdra, err)
	}

	if _, err = service.CreateSpace(
		ctx,
		"owner",
		Space{Name: "Autre", Slug: "maison"},
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("duplicate slug error = %v, want invalid", err)
	}

	// Another space takes "x"; renaming the plain space to it is refused below.
	if _, err = service.CreateSpace(ctx, "owner", Space{Name: "Autre", Slug: "x"}); err != nil {
		t.Fatal(err)
	}

	if _, err = service.CreateSpace(ctx, "other", Space{Name: "Maison", Slug: "maison"}); err != nil {
		t.Fatalf("another owner may reuse the slug: %v", err)
	}

	renamed, err := service.UpdateSpace(ctx, Space{
		ID: girdra.ID, OwnerID: "owner", Name: "Maison principale", Version: girdra.Version,
	})
	if err != nil || renamed.Slug != "maison" {
		t.Fatalf("update without slug = %+v, %v; want slug kept", renamed, err)
	}

	cleared, err := service.UpdateSpace(ctx, Space{
		ID: girdra.ID, OwnerID: "owner", Name: "Maison principale", Version: renamed.Version, SlugSet: true,
	})
	if err != nil || cleared.Slug != "" {
		t.Fatalf("update with empty slug = %+v, %v; want slug cleared", cleared, err)
	}

	if _, err = service.UpdateSpace(ctx, Space{
		ID: plain.ID, OwnerID: "owner", Name: plain.Name, Version: plain.Version, Slug: "x", SlugSet: true,
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("update to a taken slug = %v, want invalid", err)
	}
}

func TestSlugCannotShadowTheIdOfASibling(t *testing.T) {
	siblings := []slugSibling{{ID: "achats"}, {ID: "self", Slug: "mine"}}

	if !slugTaken("achats", "new", siblings) {
		t.Fatal("a slug equal to a sibling id must be refused")
	}

	if slugTaken("mine", "self", siblings) {
		t.Fatal("a node keeps its own slug")
	}
}

func TestFolderAndListSlugsAreUniquePerParent(t *testing.T) {
	service, _ := newHierarchyService()
	ctx := context.Background()
	girdra := mustSpace(t, service, "Maison")
	work := mustSpace(t, service, "Travail")

	if _, err := service.CreateFolder(
		ctx,
		"owner",
		Folder{SpaceID: girdra.ID, Name: "Achats", Slug: "achats"},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := service.CreateFolder(
		ctx,
		"owner",
		Folder{SpaceID: girdra.ID, Name: "Bis", Slug: "achats"},
	); !errors.Is(
		err,
		domain.ErrInvalid,
	) {
		t.Fatalf("duplicate folder slug in a space = %v, want invalid", err)
	}

	moving, err := service.CreateFolder(ctx, "owner", Folder{SpaceID: work.ID, Name: "Achats", Slug: "achats"})
	if err != nil {
		t.Fatalf("same folder slug in another space: %v", err)
	}

	moved, err := service.MoveFolder(ctx, "owner", moving.ID, girdra.ID, 1, moving.Version)
	if err != nil || moved.Slug != "" {
		t.Fatalf("move into a space using the slug = %+v, %v; want slug dropped", moved, err)
	}

	folder := mustFolder(t, service, girdra.ID, "Courses")
	first := mustList(t, service, OrganizationList{SpaceID: girdra.ID, FolderID: folder.ID, Slug: "semaine"})

	if _, err = service.CreateList(ctx, "owner", OrganizationList{
		Name: "Bis", SpaceID: girdra.ID, FolderID: folder.ID, Slug: "semaine",
	}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("duplicate list slug in a folder = %v, want invalid", err)
	}

	direct := mustList(t, service, OrganizationList{SpaceID: girdra.ID, Slug: "semaine"})

	renamed, err := service.UpdateList(ctx, OrganizationList{
		ID: first.ID, OwnerID: "owner", Name: "Semaine", Domain: first.Domain,
		Visibility: first.Visibility, Version: first.Version,
	})
	if err != nil || renamed.Slug != "semaine" {
		t.Fatalf("update without slug = %+v, %v; want slug kept", renamed, err)
	}

	movedList, err := service.MoveList(ctx, "owner", direct.ID, direct.Version, girdra.ID, folder.ID, 2)
	if err != nil || movedList.Slug != "" {
		t.Fatalf("move list into a folder using the slug = %+v, %v; want slug dropped", movedList, err)
	}
}
