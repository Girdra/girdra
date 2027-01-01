package mcp

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/productivity"
)

type productivityMCPRepo struct {
	productivity.OrganizationRepository
	views      map[string]productivity.SavedView
	lists      map[string]productivity.FollowUpList
	dashboards map[string]productivity.Dashboard
	orgLists   map[string]productivity.OrganizationList
	items      map[string][]productivity.Item
}

func (r *productivityMCPRepo) CreateDashboard(_ context.Context, v productivity.Dashboard) error {
	r.dashboards[v.ID] = v

	return nil
}

func (r *productivityMCPRepo) GetDashboard(_ context.Context, owner, id string) (productivity.Dashboard, error) {
	dashboard, ok := r.dashboards[id]
	if !ok || dashboard.OwnerID != owner {
		return productivity.Dashboard{}, domain.ErrNotFound
	}

	return dashboard, nil
}

func (r *productivityMCPRepo) ListDashboards(_ context.Context, owner string) ([]productivity.Dashboard, error) {
	result := make([]productivity.Dashboard, 0)

	for _, dashboard := range r.dashboards {
		if dashboard.OwnerID == owner {
			result = append(result, dashboard)
		}
	}

	return result, nil
}

func (r *productivityMCPRepo) UpdateDashboard(_ context.Context, v productivity.Dashboard) error {
	r.dashboards[v.ID] = v

	return nil
}

func (r *productivityMCPRepo) ListOrganizationLists(
	_ context.Context,
	owner string,
	_ productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	out := make([]productivity.OrganizationList, 0, len(r.orgLists))
	for _, list := range r.orgLists {
		if list.OwnerID == owner {
			out = append(out, list)
		}
	}

	return out, nil
}

func (r *productivityMCPRepo) ListFieldDefinitions(
	context.Context,
	string,
	string,
	productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	return nil, nil
}

func (r *productivityMCPRepo) ListItems(
	_ context.Context,
	owner, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	return r.items[listID], nil
}

func (r *productivityMCPRepo) CreateView(_ context.Context, v productivity.SavedView) error {
	r.views[v.ID] = v

	return nil
}

func (r *productivityMCPRepo) EnsureView(
	_ context.Context,
	v productivity.SavedView,
) (productivity.SavedView, bool, error) {
	if current, ok := r.views[v.ID]; ok {
		return current, false, nil
	}

	r.views[v.ID] = v

	return v, true, nil
}

func (r *productivityMCPRepo) GetView(_ context.Context, owner, id string) (productivity.SavedView, error) {
	v, ok := r.views[id]
	if !ok || v.OwnerID != owner {
		return productivity.SavedView{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *productivityMCPRepo) ListViews(
	_ context.Context,
	owner string,
	_ productivity.Filter,
) ([]productivity.SavedView, error) {
	out := make([]productivity.SavedView, 0)

	for _, v := range r.views {
		if v.OwnerID == owner {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *productivityMCPRepo) UpdateView(_ context.Context, v productivity.SavedView) error {
	if _, ok := r.views[v.ID]; !ok {
		return domain.ErrNotFound
	}

	r.views[v.ID] = v

	return nil
}

func (r *productivityMCPRepo) CreateList(_ context.Context, v productivity.FollowUpList) error {
	r.lists[v.ID] = v

	return nil
}

func (r *productivityMCPRepo) GetList(_ context.Context, owner, id string) (productivity.FollowUpList, error) {
	v, ok := r.lists[id]
	if !ok || v.OwnerID != owner {
		return productivity.FollowUpList{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *productivityMCPRepo) ListLists(
	_ context.Context,
	owner string,
	_ productivity.Filter,
) ([]productivity.FollowUpList, error) {
	out := make([]productivity.FollowUpList, 0)

	for _, v := range r.lists {
		if v.OwnerID == owner {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *productivityMCPRepo) UpdateList(_ context.Context, v productivity.FollowUpList) error {
	if _, ok := r.lists[v.ID]; !ok {
		return domain.ErrNotFound
	}

	r.lists[v.ID] = v

	return nil
}

type productivityMCPClock struct{}

func (productivityMCPClock) Now() time.Time { return time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC) }

func newProductivityMCP(repo *productivityMCPRepo) *Services {
	service := withTestSecurityAudit(
		NewCutoverRuntime(nil, nil, nil, nil, nil),
	)

	return service.WithProductivity(productivity.NewService(repo, repo, productivityMCPClock{}))
}

func TestProductivityMCPScopesOwnersAndArchiveRestore(t *testing.T) {
	repo := &productivityMCPRepo{
		views:      map[string]productivity.SavedView{},
		lists:      map[string]productivity.FollowUpList{},
		dashboards: map[string]productivity.Dashboard{},
		orgLists:   map[string]productivity.OrganizationList{},
		items:      map[string][]productivity.Item{},
	}
	repo.orgLists["achats"] = productivity.OrganizationList{
		ID: "achats", OwnerID: "owner-a", Name: "Purchases", Version: 1,
	}
	service := newProductivityMCP(repo)

	dashboard := callMCPTool(t, service, mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_create_productivity_dashboard",
		`{"name":"Purchases","listIds":["achats"],"widgets":[{"id":"count","title":"Items","kind":"count"}]}`)
	if strings.Contains(dashboard, "isError") || len(repo.dashboards) != 1 {
		t.Fatalf("dashboard create failed: %s", dashboard)
	}

	dashboardList := callMCPTool(t, service, mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_list_productivity_dashboards", `{}`)
	if strings.Contains(dashboardList, "isError") || !strings.Contains(dashboardList, "Purchases") {
		t.Fatalf("dashboard list failed: %s", dashboardList)
	}

	var dashboardID string
	for id := range repo.dashboards {
		dashboardID = id
	}

	dashboardRead := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_get_productivity_dashboard",
		`{"id":"`+dashboardID+`"}`,
	)
	if strings.Contains(dashboardRead, "isError") {
		t.Fatalf("dashboard read model failed: %s", dashboardRead)
	}

	hiddenDashboard := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-b", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_get_productivity_dashboard",
		`{"id":"`+dashboardID+`"}`,
	)
	if !strings.Contains(hiddenDashboard, "not found") && !strings.Contains(hiddenDashboard, "introuvable") {
		t.Fatalf("cross-owner dashboard read was not rejected: %s", hiddenDashboard)
	}

	archivedDashboard := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_archive_productivity_dashboard",
		`{"id":"`+dashboardID+`","version":1}`,
	)
	if strings.Contains(archivedDashboard, "isError") || repo.dashboards[dashboardID].ArchivedAt == nil {
		t.Fatalf("dashboard archive failed: %s", archivedDashboard)
	}

	restoredDashboard := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_restore_productivity_dashboard",
		`{"id":"`+dashboardID+`","version":2}`,
	)
	if strings.Contains(restoredDashboard, "isError") || repo.dashboards[dashboardID].ArchivedAt != nil {
		t.Fatalf("dashboard restore failed: %s", restoredDashboard)
	}

	denied := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_create_saved_view",
		`{"name":"Purchases","domain":"purchases","filters":{},"sort":"","groupBy":"","density":"compact"}`,
	)
	if !strings.Contains(denied, "scope girdra.write required") {
		t.Fatalf("write scope was not enforced: %s", denied)
	}

	created := callMCPTool(
		t,
		service,
		mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_create_follow_up_list",
		`{"name":"To do","description":"","domain":"purchases","order":1,"resources":[{"domain":"purchases","id":"purchase-1"}]}`,
	)
	if strings.Contains(created, "isError") {
		t.Fatalf("create failed: %s", created)
	}

	if len(repo.lists) != 1 {
		t.Fatalf("created lists = %d", len(repo.lists))
	}

	var list productivity.FollowUpList
	for _, value := range repo.lists {
		list = value
	}

	visible := callMCPTool(t, service, mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_get_follow_up_list", `{"id":"`+list.ID+`"}`)
	if strings.Contains(visible, "isError") {
		t.Fatalf("owner cannot read own resource: %s", visible)
	}

	hidden := callMCPTool(t, service, mcpauth.Token{Subject: "owner-b", Scopes: []string{mcpauth.ScopeRead}},
		"girdra_get_follow_up_list", `{"id":"`+list.ID+`"}`)
	if !strings.Contains(hidden, "not found") && !strings.Contains(hidden, "introuvable") {
		t.Fatalf("cross-owner read was not rejected: %s", hidden)
	}

	archived := callMCPTool(t, service, mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_archive_follow_up_list", `{"id":"`+list.ID+`","version":1}`)
	if strings.Contains(archived, "isError") || !repo.lists[list.ID].IsArchived() {
		t.Fatalf("archive failed: %s", archived)
	}

	restored := callMCPTool(t, service, mcpauth.Token{Subject: "owner-a", Scopes: []string{mcpauth.ScopeWrite}},
		"girdra_restore_follow_up_list", `{"id":"`+list.ID+`","version":2}`)
	if strings.Contains(restored, "isError") || repo.lists[list.ID].IsArchived() {
		t.Fatalf("restore failed: %s", restored)
	}
}
