package productivity

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"girdra.dev/girdra/internal/domain"
)

type dashboardMemoryRepo struct {
	SavedViewRepository
	FollowUpListRepository
	OrganizationRepository
	dashboards map[string]Dashboard
	lists      map[string]OrganizationList
	items      map[string][]Item
	fields     map[string][]FieldDefinition
}

type dashboardBatchResolver struct {
	batches [][]ResourceRef
}

func (r *dashboardBatchResolver) ResolveSource(
	_ context.Context, _ string, ref ResourceRef,
) (ResolvedSource, error) {
	return ResolvedSource{Available: true, Title: ref.ID}, nil
}

func (r *dashboardBatchResolver) ResolveSources(
	_ context.Context, _ string, refs []ResourceRef,
) ([]ResolvedSource, error) {
	r.batches = append(r.batches, append([]ResourceRef(nil), refs...))

	sources := make([]ResolvedSource, len(refs))
	for index, ref := range refs {
		sources[index] = ResolvedSource{Available: true, Title: ref.ID}
		if ref.ID == "archived-source" {
			sources[index].Archived = true
		}
	}

	return sources, nil
}

func (r *dashboardMemoryRepo) CreateDashboard(_ context.Context, v Dashboard) error {
	r.dashboards[v.ID] = v

	return nil
}

func (r *dashboardMemoryRepo) GetDashboard(_ context.Context, owner, id string) (Dashboard, error) {
	v, ok := r.dashboards[id]
	if !ok || v.OwnerID != owner {
		return Dashboard{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *dashboardMemoryRepo) ListDashboards(_ context.Context, owner string) ([]Dashboard, error) {
	out := make([]Dashboard, 0)

	for _, dashboard := range r.dashboards {
		if dashboard.OwnerID == owner {
			out = append(out, dashboard)
		}
	}

	return out, nil
}

func (r *dashboardMemoryRepo) UpdateDashboard(_ context.Context, v Dashboard) error {
	current, ok := r.dashboards[v.ID]
	if !ok || current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.dashboards[v.ID] = v

	return nil
}

func (r *dashboardMemoryRepo) GetOrganizationList(_ context.Context, owner, id string) (OrganizationList, error) {
	v, ok := r.lists[id]
	if !ok || v.OwnerID != owner {
		return OrganizationList{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *dashboardMemoryRepo) ListOrganizationLists(
	_ context.Context,
	owner string,
	_ OrganizationFilter,
) ([]OrganizationList, error) {
	out := make([]OrganizationList, 0, len(r.lists))
	for _, list := range r.lists {
		if list.OwnerID == owner {
			out = append(out, list)
		}
	}

	return out, nil
}

func (r *dashboardMemoryRepo) ListItems(_ context.Context, owner, listID string, _ OrganizationFilter) ([]Item, error) {
	return r.items[listID], nil
}

func (r *dashboardMemoryRepo) ListFieldDefinitions(
	_ context.Context,
	owner, listID string,
	_ OrganizationFilter,
) ([]FieldDefinition, error) {
	return r.fields[listID], nil
}

func TestDashboardReadModelEvaluatesTypedWidgetsServerSide(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	amountOne, amountTwo := int64(2500), int64(4500)
	numberOne, numberTwo := 4.0, 9.0
	dueLater := now.Add(48 * time.Hour)
	dueSooner := now.Add(24 * time.Hour)
	completed := now
	repo := &dashboardMemoryRepo{
		dashboards: map[string]Dashboard{},
		lists: map[string]OrganizationList{
			"list-1": {ID: "list-1", OwnerID: "owner", Name: "Travaux", Version: 1},
		},
		items: map[string][]Item{
			"list-1": {
				{
					ID:          "item-1",
					ListID:      "list-1",
					OwnerID:     "owner",
					Title:       "Peindre",
					Status:      "done",
					CompletedAt: &completed,
					DueAt:       &dueLater,
					Fields: map[string]CustomValue{
						"cost":  {Type: FieldAmount, Amount: &amountOne},
						"score": {Type: FieldNumber, Number: &numberOne},
						"phase": {Type: FieldSelect, Option: "interior"},
					},
				},
				{
					ID:      "item-2",
					ListID:  "list-1",
					OwnerID: "owner",
					Title:   "Réparer",
					Status:  "todo",
					DueAt:   &dueSooner,
					Fields: map[string]CustomValue{
						"cost":  {Type: FieldAmount, Amount: &amountTwo},
						"score": {Type: FieldNumber, Number: &numberTwo},
						"phase": {Type: FieldSelect, Option: "interior"},
					},
				},
			},
		},
		fields: map[string][]FieldDefinition{
			"list-1": {
				{ID: "cost", Type: FieldAmount},
				{ID: "score", Type: FieldNumber},
				{ID: "phase", Type: FieldSelect},
			},
		},
	}
	service := NewService(repo, repo, clock{})
	formula := &Formula{
		Name: "Score moyen", ResultType: FormulaNumber,
		Expression: []FormulaInstruction{
			{Op: FormulaField, Field: "score"},
			{Op: FormulaConst, Type: FormulaNumber, Constant: 1},
			{Op: FormulaAdd},
		},
	}

	dashboard, err := service.CreateDashboard(
		context.Background(),
		"owner",
		"Travaux",
		[]string{"list-1"},
		[]DashboardWidget{
			{ID: "count", Title: "Items", Kind: WidgetCount},
			{ID: "sum", Title: "Coût prévu", Kind: WidgetSum, Field: "cost"},
			{ID: "progress", Title: "Progression", Kind: WidgetProgress},
			{ID: "deadline", Title: "Prochaine échéance", Kind: WidgetDeadline},
			{ID: "formula", Title: "Score", Kind: WidgetAverage, Field: "score", Formula: formula},
			{ID: "distribution", Title: "Répartition", Kind: WidgetDistribution, Field: "phase"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	model, err := service.BuildDashboardReadModel(context.Background(), "owner", dashboard.ID)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]WidgetValue{}
	for _, widget := range model.Widgets {
		got[widget.ID] = widget
	}

	if got["count"].Count != 2 || got["sum"].Amount == nil || *got["sum"].Amount != "7000" ||
		got["progress"].Progress != 50 ||
		got["formula"].Value != 7.5 ||
		got["deadline"].DueAt == nil ||
		!got["deadline"].DueAt.Equal(dueSooner) ||
		got["distribution"].ByValue["interior"] != 2 {
		t.Fatalf("unexpected server read model: %+v", got)
	}
}

func TestDashboardValidatesFormulaFieldTypesAndVersion(t *testing.T) {
	repo := &dashboardMemoryRepo{
		dashboards: map[string]Dashboard{},
		lists: map[string]OrganizationList{
			"list-1": {ID: "list-1", OwnerID: "owner", Name: "Achats", Version: 1},
		},
		fields: map[string][]FieldDefinition{"list-1": {{ID: "price", Type: FieldAmount}}},
	}
	service := NewService(repo, repo, clock{})

	formula := &Formula{
		Name: "Price", ResultType: FormulaNumber,
		Expression: []FormulaInstruction{{Op: FormulaField, Field: "price"}},
	}
	if _, err := service.CreateDashboard(context.Background(), "owner", "Invalid", []string{"list-1"},
		[]DashboardWidget{{ID: "sum", Title: "Somme", Kind: WidgetSum, Field: "price", Formula: formula}}); err == nil {
		t.Fatal("expected formula output type mismatch to be rejected")
	}
}

func TestDashboardUsesResolvedV11BusinessAmount(t *testing.T) {
	ref := ResourceRef{Domain: "purchases", ID: "purchase-1"}
	amount := int64(12345)
	repo := &dashboardMemoryRepo{
		dashboards: map[string]Dashboard{},
		lists: map[string]OrganizationList{
			"achats": {ID: "achats", OwnerID: "owner", Name: "Achats", Domain: "purchases", Version: 1},
		},
		items: map[string][]Item{"achats": {{
			ID: "item", OwnerID: "owner", ListID: "achats", Resource: &ref, Version: 1,
		}}},
		fields: map[string][]FieldDefinition{
			"achats": {{
				ID: "achats:amountCents", Name: "amountCents", Type: FieldAmount,
				Provenance: "default_migration:field",
			}},
		},
	}

	service := NewService(repo, repo, clock{}, &memorySourceResolver{sources: map[ResourceRef]ResolvedSource{
		ref: {Available: true, Amount: &amount},
	}})

	dashboard, err := service.CreateDashboard(
		context.Background(), "owner", "Finances", []string{"achats"},
		[]DashboardWidget{{ID: "sum", Title: "Montant courant", Kind: WidgetSum, Field: "achats:amountCents"}},
	)
	if err != nil {
		t.Fatalf("current source amount should be available in the read model: %v", err)
	}

	model, err := service.BuildDashboardReadModel(context.Background(), "owner", dashboard.ID)
	if err != nil || len(model.Widgets) != 1 || model.Widgets[0].Amount == nil ||
		*model.Widgets[0].Amount != strconv.FormatInt(amount, 10) {
		t.Fatalf("dashboard did not resolve source amount: model=%+v err=%v", model, err)
	}
}

func TestDashboardArchiveRestoreUsesOptimisticVersion(t *testing.T) {
	repo := &dashboardMemoryRepo{
		dashboards: map[string]Dashboard{},
		lists: map[string]OrganizationList{
			"list-1": {ID: "list-1", OwnerID: "owner", Name: "Achats", Version: 1},
		},
	}
	service := NewService(repo, repo, clock{})

	dashboard, err := service.CreateDashboard(
		context.Background(), "owner", "Suivi", []string{"list-1"},
		[]DashboardWidget{{ID: "count", Title: "Éléments", Kind: WidgetCount}},
	)
	if err != nil {
		t.Fatal(err)
	}

	archived, err := service.ArchiveDashboard(context.Background(), "owner", dashboard.ID, 1, false)
	if err != nil || archived.ArchivedAt == nil || archived.Version != 2 {
		t.Fatalf("archive = %+v, %v", archived, err)
	}

	if _, err = service.ArchiveDashboard(
		context.Background(),
		"owner",
		dashboard.ID,
		1,
		true,
	); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale archive version = %v", err)
	}

	restored, err := service.ArchiveDashboard(context.Background(), "owner", dashboard.ID, 2, true)
	if err != nil || restored.ArchivedAt != nil || restored.Version != 3 {
		t.Fatalf("restore = %+v, %v", restored, err)
	}
}

func TestDashboardReadModelAcceptsLegacySystemListAlias(t *testing.T) {
	repo := &dashboardMemoryRepo{
		dashboards: map[string]Dashboard{
			"dash": {
				ID: "dash", OwnerID: "owner", Name: "Achats", Version: 1,
				ListIDs: []string{"system:achats"},
				Widgets: []DashboardWidget{{ID: "count", Title: "Éléments", Kind: WidgetCount}},
			},
		},
		lists: map[string]OrganizationList{
			"achats": {ID: "achats", OwnerID: "owner", Name: "Achats", Version: 1},
		},
		items: map[string][]Item{
			"achats": {{ID: "item-1", ListID: "achats", OwnerID: "owner", Title: "Four", Status: "todo"}},
		},
	}
	service := &Service{dashboards: repo, organization: repo}

	model, err := service.BuildDashboardReadModel(context.Background(), "owner", "dash")
	if err != nil {
		t.Fatalf("alias legacy system:achats vers achats : %v", err)
	}

	if len(model.Dashboard.ListIDs) != 1 || model.Dashboard.ListIDs[0] != "achats" {
		t.Fatalf("list ids = %v, want canonical [achats]", model.Dashboard.ListIDs)
	}

	if len(model.Widgets) != 1 || model.Widgets[0].Count != 1 {
		t.Fatalf("count widget = %+v, want 1 item resolved through the alias", model.Widgets)
	}
}

func TestDashboardBatchesSourceResolutionWithoutIncludingArchivedSources(t *testing.T) {
	repo := &dashboardMemoryRepo{
		dashboards: map[string]Dashboard{
			"dashboard": {
				ID: "dashboard", OwnerID: "owner", Name: "Suivi",
				ListIDs: []string{"list"},
				Widgets: []DashboardWidget{{ID: "count", Title: "Items", Kind: WidgetCount}},
			},
		},
		lists: map[string]OrganizationList{
			"list": {ID: "list", OwnerID: "owner", Name: "Liste"},
		},
		items: map[string][]Item{"list": {
			{ID: "first", OwnerID: "owner", ListID: "list", Resource: &ResourceRef{Domain: "item", ID: "first-source"}},
			{
				ID:       "archived",
				OwnerID:  "owner",
				ListID:   "list",
				Resource: &ResourceRef{Domain: "item", ID: "archived-source"},
			},
			{ID: "plain", OwnerID: "owner", ListID: "list"},
		}},
	}
	resolver := &dashboardBatchResolver{}
	service := NewService(repo, repo, clock{}, resolver)

	model, err := service.BuildDashboardReadModel(context.Background(), "owner", "dashboard")
	if err != nil {
		t.Fatal(err)
	}

	if got := len(resolver.batches); got != 1 {
		t.Fatalf("batch resolver calls = %d, want one", got)
	}

	if got := len(resolver.batches[0]); got != 2 {
		t.Fatalf("batched source refs = %d, want 2", got)
	}

	if len(model.Widgets) != 1 || model.Widgets[0].Count != 2 {
		t.Fatalf("dashboard widgets = %+v, want count of one resolved and one plain item", model.Widgets)
	}
}

func TestResolveAccessibleListPrefersExactIdentifierAndRejectsUnknown(t *testing.T) {
	accessible := map[string]OrganizationList{
		"achats":        {ID: "achats"},
		"system:achats": {ID: "system:achats"},
		"system:flux":   {ID: "system:flux"},
	}

	for id, want := range map[string]string{
		"achats": "achats", "system:achats": "system:achats", "flux": "system:flux",
	} {
		got, ok := resolveAccessibleList(accessible, id)
		if !ok || got.ID != want {
			t.Fatalf("resolve(%q) = %q, %v; want %q", id, got.ID, ok, want)
		}
	}

	if _, ok := resolveAccessibleList(accessible, "inconnue"); ok {
		t.Fatal("unknown list must not resolve")
	}

	if _, ok := resolveAccessibleList(accessible, "system:inconnue"); ok {
		t.Fatal("unknown system list must not resolve")
	}
}
