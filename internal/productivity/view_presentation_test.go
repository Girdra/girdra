package productivity

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

// viewRepo is an in-memory SavedViewRepository that, unlike memoryRepo, lists
// its content so default-view bookkeeping can be observed.
type viewRepo struct{ views map[string]SavedView }

func newViewRepo() *viewRepo { return &viewRepo{views: map[string]SavedView{}} }

func (r *viewRepo) CreateView(_ context.Context, v SavedView) error {
	r.views[v.ID] = v

	return nil
}

func (r *viewRepo) EnsureView(_ context.Context, v SavedView) (SavedView, bool, error) {
	if current, ok := r.views[v.ID]; ok {
		return current, false, nil
	}

	r.views[v.ID] = v

	return v, true, nil
}

func (r *viewRepo) GetView(_ context.Context, owner, id string) (SavedView, error) {
	v, ok := r.views[id]
	if !ok || v.OwnerID != owner {
		return SavedView{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *viewRepo) ListViews(_ context.Context, owner string, _ Filter) ([]SavedView, error) {
	out := make([]SavedView, 0, len(r.views))

	for _, v := range r.views {
		if v.OwnerID == owner {
			out = append(out, v)
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })

	return out, nil
}

func (r *viewRepo) UpdateView(_ context.Context, v SavedView) error {
	r.views[v.ID] = v

	return nil
}

func listConfiguration(listID string) *ViewConfiguration {
	return &ViewConfiguration{
		Kind: ViewList, ListIDs: []string{listID}, Columns: []ViewColumn{{Field: "title"}},
		Density: configurationDensityComfortable,
	}
}

func newListView(name, listID string) SavedView {
	return SavedView{
		OwnerID: "owner", Name: name, Domain: "follow_up_list", Density: "comfortable",
		Configuration: listConfiguration(listID),
		Location:      &ViewLocation{Level: ViewLocationList, ID: listID},
	}
}

func TestSavedViewLocationIsExplicitOrDeducedFromTheSingleListConfiguration(t *testing.T) {
	legacy := SavedView{Configuration: listConfiguration("list-1")}
	if got := legacy.EffectiveLocation(); got == nil || got.Level != ViewLocationList || got.ID != "list-1" {
		t.Fatalf("legacy location = %+v, want list-1", got)
	}

	if (SavedView{}).EffectiveLocation() != nil {
		t.Fatal("a view without location nor configuration has no location")
	}

	explicit := SavedView{
		Location:      &ViewLocation{Level: ViewLocationList, ID: "list-2"},
		Configuration: listConfiguration("list-1"),
	}
	if got := explicit.EffectiveLocation(); got.ID != "list-2" {
		t.Fatalf("explicit location must win, got %+v", got)
	}
}

func TestSavedViewRejectsInvalidPresentationAttributes(t *testing.T) {
	service := NewService(newViewRepo(), &listRepo{}, clock{})

	cases := map[string]func(*SavedView){
		"unknown level":                  func(v *SavedView) { v.Location = &ViewLocation{Level: "folder", ID: "f"} },
		"empty ID":                       func(v *SavedView) { v.Location = &ViewLocation{Level: ViewLocationList, ID: " "} },
		"invalid icon":                   func(v *SavedView) { v.Icon = "Star !" },
		"icon too long":                  func(v *SavedView) { v.Icon = strings.Repeat("a", maxViewIconLength+1) },
		"negative order":                 func(v *SavedView) { v.Order = -1 },
		"order too large":                func(v *SavedView) { v.Order = maxViewOrder + 1 },
		"default without a location":     func(v *SavedView) { v.Location, v.Configuration, v.Default = nil, nil, true },
		"default without a location bis": func(v *SavedView) { v.Location, v.Default = nil, true; v.Configuration.ListIDs = nil },
		"template with a list":           func(v *SavedView) { v.Location = &ViewLocation{Level: ViewLocationTemplate, ID: "l"} },
		"default template": func(v *SavedView) {
			v.Location, v.Default = &ViewLocation{Level: ViewLocationTemplate}, true
		},
		"pinned template": func(v *SavedView) { v.Location, v.Pinned = &ViewLocation{Level: ViewLocationTemplate}, true },
	}

	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			view := newListView("Vue", "list-1")
			mutate(&view)

			if _, err := service.CreateSavedView(context.Background(), view); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestSavedViewDefaultIsUniquePerLocation(t *testing.T) {
	repo := newViewRepo()
	service := NewService(repo, &listRepo{}, clock{})
	ctx := context.Background()

	first := newListView("First", "list-1")
	first.Default = true

	first, err := service.CreateSavedView(ctx, first)
	if err != nil {
		t.Fatal(err)
	}

	other := newListView("Autre liste", "list-2")
	other.Default = true

	other, err = service.CreateSavedView(ctx, other)
	if err != nil {
		t.Fatal(err)
	}

	second := newListView("Seconde", "list-1")
	second.Default = true

	second, err = service.CreateSavedView(ctx, second)
	if err != nil {
		t.Fatal(err)
	}

	if repo.views[first.ID].Default {
		t.Fatal("the previous default of the same list must be released")
	}

	if repo.views[first.ID].Version != 2 {
		t.Fatalf("released view version = %d, want 2", repo.views[first.ID].Version)
	}

	if !repo.views[second.ID].Default || !repo.views[other.ID].Default {
		t.Fatal("the new default and the default of another list must stay")
	}

	second.Default = false
	if _, err = service.UpdateView(ctx, second); err != nil {
		t.Fatal(err)
	}

	first = repo.views[first.ID]
	first.Default = true

	if _, err = service.UpdateView(ctx, first); err != nil {
		t.Fatal(err)
	}

	if !repo.views[first.ID].Default || repo.views[second.ID].Default {
		t.Fatal("updating a view as default must also release the others")
	}
}

func TestEnsureStandardViewsIsIdempotentAndPreservesCustomizations(t *testing.T) {
	repo := newViewRepo()
	service := NewService(repo, &listRepo{}, clock{})
	ctx := context.Background()

	first, err := service.EnsureStandardViews(ctx, "owner", "list-1")
	if err != nil || len(first) != 3 {
		t.Fatalf("first ensure = %d views, %v", len(first), err)
	}

	if len(repo.views) != 3 {
		t.Fatalf("stored views = %d, want 3", len(repo.views))
	}

	if got := repo.views[StandardViewID("list-1", ViewList)].Configuration.GroupBy; got != "status" {
		t.Fatalf("default List GroupBy = %q, want status", got)
	}

	if got := repo.views[StandardViewID("list-1", ViewBoard)].Configuration.GroupBy; got != "status" {
		t.Fatalf("default Board GroupBy = %q, want status", got)
	}

	boardID := StandardViewID("list-1", ViewBoard)
	board := repo.views[boardID]
	board.Name = "Mon Board"
	board.Configuration.GroupBy = "type"
	repo.views[boardID] = board

	second, err := service.EnsureStandardViews(ctx, "owner", "list-1")
	if err != nil || len(second) != 3 {
		t.Fatalf("second ensure = %d views, %v", len(second), err)
	}

	if len(repo.views) != 3 || repo.views[boardID].Name != "Mon Board" ||
		repo.views[boardID].Configuration.GroupBy != "type" {
		t.Fatalf("ensure duplicated or overwrote a standard view: %+v", repo.views[boardID])
	}
}

func TestStandardViewIdentityMustMatchConfigurationAndLocation(t *testing.T) {
	service := NewService(newViewRepo(), &listRepo{}, clock{})
	view := newListView("Liste", "list-1")
	view.ID = StandardViewID("list-1", ViewList)

	view.Configuration.Kind = ViewBoard
	if _, err := service.CreateSavedView(context.Background(), view); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("create mismatched standard identity error = %v, want ErrInvalid", err)
	}

	created := newListView("Liste", "list-1")
	created.ID = StandardViewID("list-1", ViewList)

	created, err := service.CreateSavedView(context.Background(), created)
	if err != nil {
		t.Fatal(err)
	}

	created.Location = &ViewLocation{Level: ViewLocationList, ID: "list-2"}
	if _, err = service.UpdateView(context.Background(), created); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("update mismatched standard identity error = %v, want ErrInvalid", err)
	}
}

func TestRestoreStandardViewIsIdempotentAfterConcurrentRestore(t *testing.T) {
	repo := newViewRepo()
	service := NewService(repo, &listRepo{}, clock{})

	views, err := service.EnsureStandardViews(context.Background(), "owner", "list-1")
	if err != nil {
		t.Fatal(err)
	}

	archived := views[0]
	if err = archived.ArchiveAt(time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	archived.Version++
	repo.views[archived.ID] = archived

	first, err := service.ArchiveView(context.Background(), "owner", archived.ID, archived.Version, true)
	if err != nil {
		t.Fatal(err)
	}

	second, err := service.ArchiveView(context.Background(), "owner", archived.ID, archived.Version, true)
	if err != nil || second.IsArchived() || second.Version != first.Version {
		t.Fatalf("repeated restore = %+v, %v; want same active view as first restore", second, err)
	}
}

func TestStandardViewsCannotBeArchivedAndEnsureRestoresArchivedIdentity(t *testing.T) {
	repo := newViewRepo()
	service := NewService(repo, &listRepo{}, clock{})
	ctx := context.Background()

	_, err := service.EnsureStandardViews(ctx, "owner", "list-1")
	if err != nil {
		t.Fatal(err)
	}

	standardID := StandardViewID("list-1", ViewBoard)
	if _, err = service.ArchiveView(ctx, "owner", standardID, 1, false); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("archive standard view error = %v, want ErrInvalid", err)
	}

	archived := repo.views[standardID]
	if err = archived.ArchiveAt(time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	archived.Version++
	repo.views[standardID] = archived

	ensured, err := service.EnsureStandardViews(ctx, "owner", "list-1")
	if err != nil {
		t.Fatal(err)
	}

	if len(ensured) != 3 || len(repo.views) != 3 || repo.views[standardID].IsArchived() {
		t.Fatalf("ensure failed to restore archived standard identity: %+v", repo.views[standardID])
	}
}

func TestProtectedViewRefusesChangesAndDeletionUntilUnprotected(t *testing.T) {
	repo := newViewRepo()
	service := NewService(repo, &listRepo{}, clock{})
	ctx := context.Background()

	view := newListView("Suivi", "list-1")
	view.Protected = true

	view, err := service.CreateSavedView(ctx, view)
	if err != nil {
		t.Fatal(err)
	}

	renamed := view
	renamed.Name = "Renamed"

	if _, err = service.UpdateView(ctx, renamed); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("protected update err = %v, want ErrInvalid", err)
	}

	if _, err = service.ArchiveView(ctx, "owner", view.ID, view.Version, false); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("protected archive err = %v, want ErrInvalid", err)
	}

	view.Protected = false

	view, err = service.UpdateView(ctx, view)
	if err != nil {
		t.Fatalf("unprotect: %v", err)
	}

	if view.Version != 2 || view.Protected {
		t.Fatalf("unprotected view = %+v", view)
	}

	if _, err = service.ArchiveView(ctx, "owner", view.ID, view.Version, false); err != nil {
		t.Fatalf("archive after unprotect: %v", err)
	}
}

func TestUpdateViewKeepsLocationWhenTheClientOmitsIt(t *testing.T) {
	service := NewService(newViewRepo(), &listRepo{}, clock{})
	ctx := context.Background()

	view, err := service.CreateSavedView(ctx, newListView("Suivi", "list-1"))
	if err != nil {
		t.Fatal(err)
	}

	view.Location = nil
	view.Pinned = true

	updated, err := service.UpdateView(ctx, view)
	if err != nil {
		t.Fatal(err)
	}

	if updated.Location == nil || updated.Location.ID != "list-1" || !updated.Pinned {
		t.Fatalf("updated view = %+v", updated)
	}
}

func TestViewConfigurationAcceptsExtendedControlsWithinBounds(t *testing.T) {
	config := ViewConfiguration{
		Kind: ViewList, ListIDs: []string{"list-1"},
		Columns: []ViewColumn{{Field: "title"}, {Field: "status"}, {Field: "dueAt"}, {Field: "type"}},
		Filters: []ViewFilter{
			{Field: "title", Operator: "contains", Values: []string{"x"}},
			{Field: "status", Operator: "in", Values: []string{"todo", "doing"}},
			{Field: "type", Operator: "eq", Values: []string{"task"}},
			{Field: "dueAt", Operator: "before", Values: []string{"2026-12-31"}},
			{Field: "dueAt", Operator: "after", Values: []string{"2026-01-01"}},
			{Field: "dueAt", Operator: "on", Values: []string{"2026-06-01"}},
			{Field: "dueAt", Operator: "empty"},
			{Field: "dueAt", Operator: "not-empty"},
		},
		Sorts: []ViewSort{
			{
				Field:     "status",
				Direction: "asc",
			},
			{Field: "dueAt", Direction: "desc"},
			{Field: "title", Direction: "asc"},
		},
		GroupBy: "type", Density: configurationDensityCompact,
	}
	if err := ValidateViewConfiguration(config); err != nil {
		t.Fatalf("extended configuration rejected: %v", err)
	}

	for _, group := range []string{"status", "type", "dueAt", "field:standard:tags:list-1"} {
		config.GroupBy = group
		if err := ValidateViewConfiguration(config); err != nil {
			t.Fatalf("groupBy %q rejected: %v", group, err)
		}
	}
}

func TestViewConfigurationAcceptsCompletionDateFilters(t *testing.T) {
	for _, filter := range []ViewFilter{
		{Field: "completedAt", Operator: "before", Values: []string{"2026-12-31"}},
		{Field: "completedAt", Operator: "after", Values: []string{"2026-01-01"}},
		{Field: "completedAt", Operator: "older-than-days", Values: []string{"3"}},
		{Field: "completedAt", Operator: "newer-than-days", Values: []string{"0"}},
	} {
		config := ViewConfiguration{
			Kind: ViewList, ListIDs: []string{"list-1"},
			Columns: []ViewColumn{{Field: "title"}}, Filters: []ViewFilter{filter},
			Density: configurationDensityComfortable,
		}
		if err := ValidateViewConfiguration(config); err != nil {
			t.Errorf("completion filter %#v rejected: %v", filter, err)
		}
	}
}

func TestViewConfigurationRejectsOutOfBoundsControls(t *testing.T) {
	base := func() ViewConfiguration {
		return ViewConfiguration{
			Kind: ViewList, ListIDs: []string{"list-1"}, Columns: []ViewColumn{{Field: "title"}},
			Density: configurationDensityComfortable,
		}
	}

	rejected := map[string]func(*ViewConfiguration){
		"trop de filtres": func(c *ViewConfiguration) {
			for range maxViewFilters + 1 {
				c.Filters = append(c.Filters, ViewFilter{Field: "title", Operator: "contains", Values: []string{"x"}})
			}
		},
		"trop de tris": func(c *ViewConfiguration) {
			c.Sorts = []ViewSort{
				{Field: "title", Direction: "asc"},
				{Field: "status", Direction: "asc"},
				{Field: "type", Direction: "asc"},
				{Field: "dueAt", Direction: "asc"},
			}
		},
		"duplicate sort": func(c *ViewConfiguration) {
			c.Sorts = []ViewSort{{Field: "title", Direction: "asc"}, {Field: "title", Direction: "desc"}}
		},
		"sens de tri":  func(c *ViewConfiguration) { c.Sorts = []ViewSort{{Field: "title", Direction: "up"}} },
		"champ de tri": func(c *ViewConfiguration) { c.Sorts = []ViewSort{{Field: "owner", Direction: "asc"}} },
		"malformed date": func(c *ViewConfiguration) {
			c.Filters = []ViewFilter{{Field: "dueAt", Operator: "before", Values: []string{"demain"}}}
		},
		"malformed completion date": func(c *ViewConfiguration) {
			c.Filters = []ViewFilter{{Field: "completedAt", Operator: "before", Values: []string{"demain"}}}
		},
		"seuil relatif invalide": func(c *ViewConfiguration) {
			c.Filters = []ViewFilter{{Field: "completedAt", Operator: "older-than-days", Values: []string{"-1"}}}
		},
		"empty avec valeur": func(c *ViewConfiguration) {
			c.Filters = []ViewFilter{{Field: "dueAt", Operator: "empty", Values: []string{"2026-01-01"}}}
		},
		"valeur vide": func(c *ViewConfiguration) {
			c.Filters = []ViewFilter{{Field: "status", Operator: "eq", Values: []string{" "}}}
		},
		"contains sur statut": func(c *ViewConfiguration) {
			c.Filters = []ViewFilter{{Field: "status", Operator: "contains", Values: []string{"x"}}}
		},
		"titre multi-valeurs": func(c *ViewConfiguration) {
			c.Filters = []ViewFilter{{Field: "title", Operator: "contains", Values: []string{"a", "b"}}}
		},
		"regroupement": func(c *ViewConfiguration) { c.GroupBy = "owner" },
	}

	for name, mutate := range rejected {
		t.Run(name, func(t *testing.T) {
			config := base()
			mutate(&config)

			if err := ValidateViewConfiguration(config); err == nil {
				t.Fatal("configuration accepted")
			}
		})
	}
}

func TestViewTemplateIsKeptApartFromItsSourceList(t *testing.T) {
	repo := newViewRepo()
	service := NewService(repo, &listRepo{}, clock{})
	ctx := context.Background()

	board := newListView("Board", "list-1")
	board.Default = true

	board, err := service.CreateSavedView(ctx, board)
	if err != nil {
		t.Fatal(err)
	}

	template := newListView("Board Girdra", "list-1")
	template.Location = &ViewLocation{Level: ViewLocationTemplate}

	template, err = service.CreateSavedView(ctx, template)
	if err != nil {
		t.Fatalf("create template: %v", err)
	}

	if !template.IsTemplate() || board.IsTemplate() {
		t.Fatal("only the view saved at the template level is a template")
	}

	if got := template.EffectiveLocation(); got.Level != ViewLocationTemplate {
		t.Fatalf("template location = %+v, want the template level, not its source list", got)
	}

	if !repo.views[board.ID].Default {
		t.Fatal("saving a template must not touch the default view of its source list")
	}
}
