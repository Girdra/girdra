package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

type productivityHTTPRepo struct {
	productivity.OrganizationRepository
	views       map[string]productivity.SavedView
	lists       map[string]productivity.FollowUpList
	dashboards  map[string]productivity.Dashboard
	orgLists    map[string]productivity.OrganizationList
	items       map[string][]productivity.Item
	fieldDefs   map[string][]productivity.FieldDefinition
	searchArgs  []string
	searchOwner string
}

// This French result is exercised by TestGlobalSearchFindsFrenchTextWithoutAccents; it is a search fixture, not an API message.
func (r *productivityHTTPRepo) SearchItems(
	_ context.Context, owner, query, listID, itemType, status string, includeArchived bool,
) ([]productivity.SearchResult, error) {
	r.searchOwner = owner

	r.searchArgs = []string{query, listID, itemType, status}
	if includeArchived {
		r.searchArgs = append(r.searchArgs, "archived")
	}

	return []productivity.SearchResult{{
		Item: productivity.Item{
			ID: "item-1", PublicID: "HS-394", ListID: "list-1", Type: "task",
			Title: "Café à acheter",
		},
		Excerpt:   "Un café bio",
		Highlight: "café",
	}}, nil
}

func (r *productivityHTTPRepo) CreateDashboard(_ context.Context, v productivity.Dashboard) error {
	r.dashboards[v.ID] = v

	return nil
}

func (r *productivityHTTPRepo) GetDashboard(_ context.Context, owner, id string) (productivity.Dashboard, error) {
	v, ok := r.dashboards[id]
	if !ok || v.OwnerID != owner {
		return productivity.Dashboard{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *productivityHTTPRepo) ListDashboards(_ context.Context, owner string) ([]productivity.Dashboard, error) {
	out := make([]productivity.Dashboard, 0)

	for _, dashboard := range r.dashboards {
		if dashboard.OwnerID == owner {
			out = append(out, dashboard)
		}
	}

	return out, nil
}

func (r *productivityHTTPRepo) UpdateDashboard(_ context.Context, v productivity.Dashboard) error {
	r.dashboards[v.ID] = v

	return nil
}

func (r *productivityHTTPRepo) GetOrganizationList(
	_ context.Context,
	owner, id string,
) (productivity.OrganizationList, error) {
	v, ok := r.orgLists[id]
	if !ok || v.OwnerID != owner {
		return productivity.OrganizationList{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *productivityHTTPRepo) ListOrganizationLists(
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

func (r *productivityHTTPRepo) ListItems(
	_ context.Context,
	owner, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	return r.items[listID], nil
}

func (r *productivityHTTPRepo) ListFieldDefinitions(
	_ context.Context,
	owner, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	return r.fieldDefs[listID], nil
}

func (r *productivityHTTPRepo) CreateFieldDefinition(_ context.Context, field productivity.FieldDefinition) error {
	r.fieldDefs[field.ListID] = append(r.fieldDefs[field.ListID], field)

	return nil
}

func (r *productivityHTTPRepo) CreateView(_ context.Context, v productivity.SavedView) error {
	r.views[v.ID] = v

	return nil
}

func (r *productivityHTTPRepo) EnsureView(
	_ context.Context,
	v productivity.SavedView,
) (productivity.SavedView, bool, error) {
	if current, ok := r.views[v.ID]; ok {
		return current, false, nil
	}

	r.views[v.ID] = v

	return v, true, nil
}

func (r *productivityHTTPRepo) GetView(_ context.Context, owner, id string) (productivity.SavedView, error) {
	v, ok := r.views[id]
	if !ok || v.OwnerID != owner {
		return productivity.SavedView{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *productivityHTTPRepo) ListViews(
	_ context.Context,
	owner string,
	f productivity.Filter,
) ([]productivity.SavedView, error) {
	out := make([]productivity.SavedView, 0)

	for _, v := range r.views {
		if v.OwnerID == owner && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *productivityHTTPRepo) UpdateView(_ context.Context, v productivity.SavedView) error {
	current, ok := r.views[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.views[v.ID] = v

	return nil
}

func (r *productivityHTTPRepo) CreateList(_ context.Context, v productivity.FollowUpList) error {
	r.lists[v.ID] = v

	return nil
}

func (r *productivityHTTPRepo) GetList(_ context.Context, owner, id string) (productivity.FollowUpList, error) {
	v, ok := r.lists[id]
	if !ok || v.OwnerID != owner {
		return productivity.FollowUpList{}, domain.ErrNotFound
	}

	return v, nil
}

func (r *productivityHTTPRepo) ListLists(
	_ context.Context,
	owner string,
	f productivity.Filter,
) ([]productivity.FollowUpList, error) {
	out := make([]productivity.FollowUpList, 0)

	for _, v := range r.lists {
		if v.OwnerID == owner && (f.Archived == nil || *f.Archived == v.IsArchived()) {
			out = append(out, v)
		}
	}

	return out, nil
}

func (r *productivityHTTPRepo) UpdateList(_ context.Context, v productivity.FollowUpList) error {
	current, ok := r.lists[v.ID]
	if !ok || current.OwnerID != v.OwnerID {
		return domain.ErrNotFound
	}

	if current.Version+1 != v.Version {
		return domain.ErrConflict
	}

	r.lists[v.ID] = v

	return nil
}

func productivityHTTPServer(t *testing.T) (*httptest.Server, *productivityHTTPRepo) {
	t.Helper()

	cfg := config.Config{Environment: "development"}
	state := settings.RuntimeSettings{
		AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
		Version: 1, UpdatedAt: fixedClock{}.Now(),
	}

	controller := settings.NewController(settings.NewService(&runtimeRepository{value: state}, fixedClock{}),
		auth.NewBuilder(cfg), zap.NewNop(), cfg.Environment)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	repo := &productivityHTTPRepo{
		views:      map[string]productivity.SavedView{},
		lists:      map[string]productivity.FollowUpList{},
		dashboards: map[string]productivity.Dashboard{},
		orgLists:   map[string]productivity.OrganizationList{},
		items:      map[string][]productivity.Item{},
		fieldDefs:  map[string][]productivity.FieldDefinition{},
	}
	handler := &Handler{
		settings:     controller,
		productivity: productivity.NewService(repo, repo, fixedClock{}),
		organization: productivity.NewOrganizationService(repo, fixedClock{}),
		globalSearch: repo,
	}

	return httptest.NewServer(NewRouter(cfg, zap.NewNop(), auth.NewManager(controller), handler)), repo
}

func TestProductivityHTTPCRUDArchiveRestoreConflictAndInvalidPayload(t *testing.T) {
	server, _ := productivityHTTPServer(t)
	defer server.Close()

	client := server.Client()

	response, err := client.Post(
		server.URL+"/api/v1/saved-views",
		"application/json",
		strings.NewReader(
			`{"name":"Purchases","domain":"purchases","filters":{"status":"todo"},"sort":"name","groupBy":"","density":"confortable","configuration":{"kind":"table","listIds":["list-1"],"columns":[{"field":"title"},{"field":"status"}],"filters":[{"field":"status","operator":"eq","values":["todo"]}],"sorts":[{"field":"title","direction":"asc"}],"density":"comfortable"}}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d", response.StatusCode)
	}

	var view savedViewBody
	if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if view.Version != 1 || view.OwnerID != "development@local" {
		t.Fatalf("unexpected view: %+v", view)
	}

	if view.Density != "confortable" {
		t.Fatalf("legacy density = %q, want confortable", view.Density)
	}

	if view.Configuration == nil || view.Configuration.Kind != productivity.ViewTable ||
		view.Configuration.Density != "comfortable" ||
		len(view.Configuration.Filters) != 1 || view.Configuration.Filters[0].Operator != "eq" {
		t.Fatalf("saved view configuration was not persisted: %+v", view.Configuration)
	}

	unsupported, err := client.Post(
		server.URL+"/api/v1/saved-views",
		"application/json",
		strings.NewReader(
			`{"name":"Multi-listes","domain":"purchases","filters":{},"sort":"title","groupBy":"","density":"comfortable","configuration":{"kind":"table","listIds":["list-1","list-2"],"columns":[{"field":"title"}],"filters":[],"sorts":[],"density":"comfortable"}}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	if unsupported.StatusCode != http.StatusUnprocessableEntity {
		_ = unsupported.Body.Close()
		t.Fatalf("unsupported view status = %d, want %d", unsupported.StatusCode, http.StatusUnprocessableEntity)
	}

	_ = unsupported.Body.Close()

	request, _ := http.NewRequest(
		http.MethodPut,
		server.URL+"/api/v1/saved-views/"+view.ID,
		strings.NewReader(
			`{"name":"Gewijzigd","domain":"purchases","filters":{},"sort":"updated","groupBy":"","density":"compact","version":1}`,
		),
	)
	request.Header.Set("Content-Type", "application/json")

	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", response.StatusCode)
	}

	_ = response.Body.Close()

	request, _ = http.NewRequest(http.MethodPost, server.URL+"/api/v1/saved-views/"+view.ID+"/archive",
		strings.NewReader(`{"version":1}`))
	request.Header.Set("Content-Type", "application/json")

	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusConflict {
		t.Fatalf("stale archive status = %d", response.StatusCode)
	}

	_ = response.Body.Close()

	response, err = client.Post(
		server.URL+"/api/v1/follow-up-lists",
		"application/json",
		strings.NewReader(
			`{"name":"To do","description":"","domain":"purchases","order":1,"resources":[{"domain":"purchases","id":"purchase-1"}]}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("list create status = %d", response.StatusCode)
	}

	_ = response.Body.Close()

	response, err = client.Post(server.URL+"/api/v1/follow-up-lists", "application/json",
		strings.NewReader(`{"name":"Invalide","domain":"purchases","resources":[{"domain":"/purchases/1","id":""}]}`))
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid payload status = %d", response.StatusCode)
	}

	_ = response.Body.Close()
}

func TestEnsureStandardViewsHTTPIsIdempotentAndPreservesCustomizations(t *testing.T) {
	server, repo := productivityHTTPServer(t)
	defer server.Close()

	ensure := func() []savedViewBody {
		response, err := server.Client().Post(
			server.URL+"/api/v1/saved-views/ensure-standard",
			"application/json",
			strings.NewReader(`{"listId":"list-1"}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("ensure status = %d: %s", response.StatusCode, body)
		}

		var views []savedViewBody
		if err := json.NewDecoder(response.Body).Decode(&views); err != nil {
			t.Fatal(err)
		}

		return views
	}

	first := ensure()
	boardID := productivity.StandardViewID("list-1", productivity.ViewBoard)
	customized := repo.views[boardID]
	customized.Name = "Custom board"
	repo.views[boardID] = customized
	second := ensure()

	if len(first) != 3 || len(second) != 3 || len(repo.views) != 3 {
		t.Fatalf("ensure views first=%d second=%d stored=%d", len(first), len(second), len(repo.views))
	}

	listID := productivity.StandardViewID("list-1", productivity.ViewList)
	if repo.views[listID].GroupBy != "status" || repo.views[listID].Configuration.GroupBy != "status" {
		t.Fatalf(
			"standard List grouping = legacy %q, configuration %q; want status",
			repo.views[listID].GroupBy,
			repo.views[listID].Configuration.GroupBy,
		)
	}

	if repo.views[boardID].Name != "Custom board" || second[1].ID != boardID ||
		second[1].Name != "Custom board" {
		t.Fatalf("ensure overwrote the standard view customization: %+v", second[1])
	}
}

func TestProductivityDashboardHTTPCreateAndList(t *testing.T) {
	server, repo := productivityHTTPServer(t)
	defer server.Close()

	now := fixedClock{}.Now()
	repo.orgLists["list-1"] = productivity.OrganizationList{
		ID:      "list-1",
		OwnerID: "development@local",
		Name:    "Purchases",
		Version: 1,
	}
	repo.fieldDefs["list-1"] = []productivity.FieldDefinition{
		{ID: "budget", ListID: "list-1", Name: "Budget", Type: productivity.FieldAmount, Version: 1},
	}
	repo.items["list-1"] = []productivity.Item{
		{
			ID:          "item-1",
			ListID:      "list-1",
			OwnerID:     "development@local",
			Title:       "Lampe",
			Status:      "done",
			CompletedAt: &now,
		},
		{ID: "item-2", ListID: "list-1", OwnerID: "development@local", Title: "Chaise", Status: "todo"},
	}

	response, err := server.Client().Post(server.URL+"/api/v1/dashboards", "application/json", strings.NewReader(
		`{"name":"Purchases","listIds":["list-1"],"widgets":[{"id":"count","title":"Items","kind":"count"},{"id":"progress","title":"Progress","kind":"progress"}]}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create dashboard status = %d", response.StatusCode)
	}

	if len(repo.dashboards) != 1 {
		t.Fatalf("created dashboard count = %d", len(repo.dashboards))
	}

	var created productivity.Dashboard
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	readModelResponse, err := server.Client().Get(server.URL + "/api/v1/dashboards/" + created.ID + "/read-model")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = readModelResponse.Body.Close() }()

	if readModelResponse.StatusCode != http.StatusOK {
		t.Fatalf("read model status = %d", readModelResponse.StatusCode)
	}

	var model productivity.DashboardReadModel
	if err := json.NewDecoder(readModelResponse.Body).Decode(&model); err != nil {
		t.Fatal(err)
	}

	if len(model.Widgets) != 2 || model.Widgets[0].Count != 2 || model.Widgets[1].Progress != 50 {
		t.Fatalf("unexpected HTTP read model: %+v", model)
	}

	listResponse, err := server.Client().Get(server.URL + "/api/v1/dashboards")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listResponse.Body.Close() }()

	if listResponse.StatusCode != http.StatusOK {
		t.Fatalf("list dashboards status = %d", listResponse.StatusCode)
	}

	fieldResponse, err := server.Client().Get(server.URL + "/api/v1/fields?listId=list-1")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = fieldResponse.Body.Close() }()

	if fieldResponse.StatusCode != http.StatusOK {
		t.Fatalf("list fields status = %d", fieldResponse.StatusCode)
	}

	var fields []fieldDefinitionBody
	if err := json.NewDecoder(fieldResponse.Body).Decode(&fields); err != nil {
		t.Fatal(err)
	}

	if len(fields) != 3 || fields[0].ID != "budget" || fields[2].Type != productivity.FieldTags ||
		fields[1].Provenance != "standard:priority" {
		t.Fatalf("field list query was not scoped by listId: %+v", fields)
	}

	archiveResponse, err := server.Client().Post(
		server.URL+"/api/v1/dashboards/"+created.ID+"/archive",
		"application/json",
		strings.NewReader(`{"version":1}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = archiveResponse.Body.Close() }()

	if archiveResponse.StatusCode != http.StatusOK {
		t.Fatalf("archive dashboard status = %d", archiveResponse.StatusCode)
	}

	restoreResponse, err := server.Client().Post(
		server.URL+"/api/v1/dashboards/"+created.ID+"/restore",
		"application/json",
		strings.NewReader(`{"version":2}`),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = restoreResponse.Body.Close() }()

	if restoreResponse.StatusCode != http.StatusOK {
		t.Fatalf("restore dashboard status = %d", restoreResponse.StatusCode)
	}
}

func TestSavedViewHTTPLocationPresentationAndProtection(t *testing.T) {
	server, _ := productivityHTTPServer(t)
	defer server.Close()

	client := server.Client()
	create := func(body string) (int, savedViewBody) {
		response, err := client.Post(server.URL+"/api/v1/saved-views", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		var view savedViewBody

		_ = json.NewDecoder(response.Body).Decode(&view)

		return response.StatusCode, view
	}
	update := func(id, body string) int {
		request, _ := http.NewRequest(http.MethodPut, server.URL+"/api/v1/saved-views/"+id, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")

		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = response.Body.Close() }()

		if response.StatusCode >= http.StatusBadRequest {
			var problem struct{ Detail string }

			_ = json.NewDecoder(response.Body).Decode(&problem)
			t.Logf("update %s: %d %s", id, response.StatusCode, problem.Detail)
		}

		return response.StatusCode
	}

	config := `{"kind":"list","listIds":["list-1"],"columns":[{"field":"title"}],"filters":[],"sorts":[],"density":"comfortable"}`
	status, view := create(
		`{"id":"house:install:list-1:list","name":"Suivi","domain":"follow_up_list","filters":{},"sort":"","groupBy":"","density":"comfortable",` +
			`"configuration":` + config + `,"location":{"level":"list","id":"list-1"},` +
			`"pinned":true,"protected":true,"default":true,"icon":"star","order":2}`,
	)

	if status != http.StatusOK {
		t.Fatalf("create status = %d", status)
	}

	if view.ID != "house:install:list-1:list" {
		t.Fatalf("create did not preserve the deterministic view ID: %q", view.ID)
	}

	if view.Location == nil || view.Location.ID != "list-1" || !view.Pinned || !view.Protected || !view.Default ||
		view.Icon != "star" || view.Order != 2 {
		t.Fatalf("presentation attributes were not returned: %+v", view)
	}

	rename := `{"name":"Renamed","domain":"follow_up_list","filters":{},"sort":"","groupBy":"","density":"comfortable","protected":true,"version":1}`
	if got := update(view.ID, rename); got != http.StatusUnprocessableEntity {
		t.Fatalf("protected rename status = %d, want %d", got, http.StatusUnprocessableEntity)
	}

	unprotect := `{"name":"Suivi","domain":"follow_up_list","filters":{},"sort":"","groupBy":"","density":"comfortable","version":1}`
	if got := update(view.ID, unprotect); got != http.StatusOK {
		t.Fatalf("unprotect status = %d", got)
	}

	status, _ = create(
		`{"name":"Lieu inconnu","domain":"follow_up_list","filters":{},"sort":"","groupBy":"","density":"comfortable","location":{"level":"space","id":"s"}}`,
	)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid location status = %d, want %d", status, http.StatusUnprocessableEntity)
	}

	// A view template is outside any list, so the client sends no location ID.
	status, template := create(
		`{"name":"Board · Girdra","domain":"follow_up_list","filters":{},"sort":"","groupBy":"status","density":"comfortable",` +
			`"configuration":` + config + `,"location":{"level":"template"},"pinned":false}`,
	)
	if status != http.StatusOK {
		t.Fatalf("create template status = %d, want %d", status, http.StatusOK)
	}

	if template.Location == nil || template.Location.Level != productivity.ViewLocationTemplate ||
		template.Location.ID != "" {
		t.Fatalf("template location was not returned: %+v", template.Location)
	}
}

func TestSavedViewHTTPPreservesNestedFilterExpression(t *testing.T) {
	server, _ := productivityHTTPServer(t)
	defer server.Close()

	body := `{"name":"Grouped filters","domain":"follow_up_list","filters":{},"sort":"","groupBy":"","density":"comfortable","configuration":{"kind":"table","listIds":["list-1"],"columns":[{"field":"title"}],"filters":[],"filterExpression":{"logic":"or","groups":[{"id":"group-1","logic":"and","order":0},{"id":"group-2","logic":"and","order":1}],"filters":[{"parentId":"group-1","order":0,"field":"status","operator":"in","values":["In progress"]},{"parentId":"group-1","order":1,"field":"completedAt","operator":"older-than-days","values":["3"]},{"parentId":"group-2","order":0,"field":"status","operator":"in","values":["To do"]},{"parentId":"group-2","order":1,"field":"dueAt","operator":"empty","values":[]}]},"sorts":[],"density":"comfortable"}}`

	response, err := server.Client().Post(server.URL+"/api/v1/saved-views", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("create saved view status = %d", response.StatusCode)
	}

	var view savedViewBody
	if err = json.NewDecoder(response.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}

	if view.Configuration == nil {
		t.Fatal("saved view configuration was not returned")
	}

	expression := view.Configuration.FilterExpression
	if expression == nil || expression.Logic != productivity.FilterLogicOr ||
		len(expression.Groups) != 2 || len(expression.Filters) != 4 ||
		expression.Groups[1].ParentID != "" || expression.Filters[1].Values[0] != "3" ||
		expression.Filters[3].Operator != "empty" {
		t.Fatalf("saved view did not preserve nested filter groups: %+v", expression)
	}
}
