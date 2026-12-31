package productivity

import (
	"context"
	"errors"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
)

type memoryRepo struct {
	views map[string]SavedView
}

func (r *memoryRepo) CreateView(_ context.Context, v SavedView) error {
	r.views[v.ID] = v

	return nil
}

func (r *memoryRepo) EnsureView(_ context.Context, v SavedView) (SavedView, bool, error) {
	if current, ok := r.views[v.ID]; ok {
		return current, false, nil
	}

	r.views[v.ID] = v

	return v, true, nil
}

func (r *memoryRepo) GetView(_ context.Context, owner, id string) (SavedView, error) {
	v, ok := r.views[id]
	if !ok || v.OwnerID != owner {
		return SavedView{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *memoryRepo) ListViews(context.Context, string, Filter) ([]SavedView, error) { return nil, nil }

func (r *memoryRepo) UpdateView(_ context.Context, v SavedView) error {
	r.views[v.ID] = v

	return nil
}

func TestItemTemplateValidatesOptionalRecurrenceDefaults(t *testing.T) {
	template := ItemTemplate{
		OwnerID: "owner@example.test", WorkspaceID: "workspace", Name: "Entretien : chaudière",
		ItemType: "Tâche", Version: 1,
	}
	if err := template.Validate(); err != nil {
		t.Fatalf("template without recurrence should remain valid: %v", err)
	}

	template.RecurrenceFrequency, template.RecurrenceInterval = "yearly", 1
	if err := template.Validate(); err != nil {
		t.Fatalf("valid yearly recurrence rejected: %v", err)
	}

	template.RecurrenceInterval = 0
	if err := template.Validate(); err == nil {
		t.Fatal("recurrence with a zero interval was accepted")
	}

	template.RecurrenceFrequency, template.RecurrenceInterval = "every-so-often", 2
	if err := template.Validate(); err == nil {
		t.Fatal("unknown recurrence frequency was accepted")
	}
}

type listRepo struct{}

func (*listRepo) CreateList(context.Context, FollowUpList) error { return nil }
func (*listRepo) GetList(context.Context, string, string) (FollowUpList, error) {
	return FollowUpList{}, domain.ErrNotFound
}

func (*listRepo) ListLists(context.Context, string, Filter) ([]FollowUpList, error) { return nil, nil }
func (*listRepo) UpdateList(context.Context, FollowUpList) error                    { return nil }

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

func TestSavedViewUpdateRejectsStaleVersionAndArchives(t *testing.T) {
	r := &memoryRepo{views: map[string]SavedView{}}
	s := NewService(r, &listRepo{}, clock{})

	v, err := s.CreateView(context.Background(), "owner", "Achats", "purchases", nil, "name", "", "compact")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = s.UpdateView(
		context.Background(),
		SavedView{ID: v.ID, OwnerID: "owner", Name: "x", Domain: "purchases", Density: "compact", Version: 0},
	); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("version: %v", err)
	}

	v, err = s.ArchiveView(context.Background(), "owner", v.ID, 1, false)
	if err != nil || !v.IsArchived() {
		t.Fatalf("archive: %v", err)
	}
}

func TestSavedViewNormalizesLegacyDensityAlias(t *testing.T) {
	repo := &memoryRepo{views: map[string]SavedView{}}
	service := NewService(repo, &listRepo{}, clock{})

	view, err := service.CreateView(
		context.Background(), "owner", "Achats", "purchases", nil, "", "", "comfortable",
	)
	if err != nil {
		t.Fatal(err)
	}

	if view.Density != "confortable" {
		t.Fatalf("legacy density response = %q, want confortable", view.Density)
	}
}

func TestFollowUpListRejectsFreeFormResource(t *testing.T) {
	s := NewService(&memoryRepo{views: map[string]SavedView{}}, &listRepo{}, clock{})

	_, err := s.CreateList(
		context.Background(),
		"owner",
		"À faire",
		"",
		"purchases",
		0,
		[]ResourceRef{{Domain: "/purchases/1", ID: ""}},
	)
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected invalid resource, got %v", err)
	}
}
