package api

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/portal"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/settings"
)

type portalRepository struct{ values []portal.Publication }

func (r *portalRepository) ListPublications(context.Context, string) ([]portal.Publication, error) {
	return r.values, nil
}

func (r *portalRepository) SavePublication(_ context.Context, _ string, value portal.Publication) error {
	r.values = append(r.values, value)

	return nil
}

func (r *portalRepository) DeletePublication(context.Context, string, portal.NodeKind, string) error {
	return nil
}

type portalCatalog struct{}

func (portalCatalog) ListLists(
	context.Context,
	string,
	productivity.OrganizationFilter,
) ([]productivity.OrganizationList, error) {
	return []productivity.OrganizationList{
		{ID: "pub", Name: "Roadmap", SpaceID: "s1"},
		{ID: "private", Name: "Salaries", SpaceID: "s2"},
	}, nil
}

func (portalCatalog) GetList(_ context.Context, _, id string) (productivity.OrganizationList, error) {
	lists, _ := portalCatalog{}.ListLists(context.Background(), "", productivity.OrganizationFilter{})
	for _, list := range lists {
		if list.ID == id {
			return list, nil
		}
	}

	return productivity.OrganizationList{}, domain.ErrNotFound
}

func (portalCatalog) ListItems(
	_ context.Context,
	_, listID string,
	_ productivity.OrganizationFilter,
) ([]productivity.Item, error) {
	if listID == "pub" {
		return []productivity.Item{
			{
				ID:          "i1",
				ListID:      "pub",
				Type:        "Feature",
				Title:       "Dark mode",
				Status:      "Backlog",
				Description: "INTERNAL-NOTE",
			},
		}, nil
	}

	return []productivity.Item{
		{ID: "i9", ListID: "private", Type: "Task", Title: "PRIVATE-TITLE", Status: "Backlog"},
	}, nil
}

func (portalCatalog) GetItemByPublicID(_ context.Context, _, _ string) (productivity.Item, error) {
	return productivity.Item{}, domain.ErrNotFound
}

func (portalCatalog) GetItem(_ context.Context, _, id string) (productivity.Item, error) {
	items := map[string]productivity.Item{
		"i1": {ID: "i1", ListID: "pub", Type: "Feature", Title: "Dark mode", Status: "Backlog"},
		"i9": {ID: "i9", ListID: "private", Type: "Task", Title: "PRIVATE-TITLE", Status: "Backlog"},
	}
	if item, ok := items[id]; ok {
		return item, nil
	}

	return productivity.Item{}, domain.ErrNotFound
}

func (portalCatalog) ListFields(
	context.Context,
	string,
	string,
	productivity.OrganizationFilter,
) ([]productivity.FieldDefinition, error) {
	return nil, nil
}

func TestPublicPortalExposesOnlyPublishedItemsAndNeedsNoSession(t *testing.T) {
	repo := &portalRepository{values: []portal.Publication{{Kind: portal.KindSpace, ID: "s1", Published: true}}}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
			Version: 1, UpdatedAt: fixedClock{}.Now(),
		}},
		func(h *Handler) { ConfigurePortal(h, portal.NewService(repo, &portalHosts{}, portalCatalog{})) },
	)
	defer server.Close()

	get := func(path string) (int, string) {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		body, _ := io.ReadAll(response.Body)

		return response.StatusCode, string(body)
	}

	status, body := get("/api/public/v1/lists")
	if status != http.StatusOK || !strings.Contains(body, "Roadmap") || strings.Contains(body, "Salaries") {
		t.Fatalf("lists = %d %s", status, body)
	}

	status, body = get("/api/public/v1/lists/pub/items")
	if status != http.StatusOK || !strings.Contains(body, "Dark mode") || strings.Contains(body, "INTERNAL-NOTE") {
		t.Fatalf("items = %d %s: the description is not published", status, body)
	}

	for _, path := range []string{"/api/public/v1/lists/private/items", "/api/public/v1/items/i9", "/api/public/v1/items/unknown"} {
		status, body = get(path)
		if status != http.StatusNotFound || strings.Contains(body, "PRIVATE-TITLE") {
			t.Fatalf("%s = %d %s, want a neutral 404", path, status, body)
		}
	}

	if status, _ = get("/api/public/v1/items/i1"); status != http.StatusOK {
		t.Fatalf("published item status = %d", status)
	}

	status, body = get("/api/public/v1/lists/pub/items?limit=1")
	if status != http.StatusOK || !strings.Contains(body, `"total":1`) || strings.Contains(body, "nextCursor") {
		t.Fatalf("paged items = %d %s", status, body)
	}

	if status, _ = get("/api/public/v1/lists/pub/items?cursor=nope"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad cursor status = %d, want 422", status)
	}
}

type portalHosts struct{ names []string }

func (r *portalHosts) ListHosts(context.Context, string) ([]portal.Host, error) {
	out := make([]portal.Host, 0, len(r.names))
	for _, name := range r.names {
		out = append(out, portal.Host{Name: name})
	}

	return out, nil
}

func (r *portalHosts) ListAllHosts(context.Context) ([]string, error) { return r.names, nil }

func (r *portalHosts) AddHost(_ context.Context, _ string, host portal.Host) error {
	r.names = append(r.names, host.Name)

	return nil
}

func (r *portalHosts) RemoveHost(context.Context, string, string) error { return nil }

func TestPortalHostServesOnlyThePortal(t *testing.T) {
	repo := &portalRepository{values: []portal.Publication{{Kind: portal.KindSpace, ID: "s1", Published: true}}}
	hosts := &portalHosts{names: []string{"community.example.com"}}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
			Version: 1, UpdatedAt: fixedClock{}.Now(),
		}},
		func(h *Handler) { ConfigurePortal(h, portal.NewService(repo, hosts, portalCatalog{})) },
	)
	defer server.Close()

	call := func(host, path string) (int, string, http.Header) {
		request, err := http.NewRequest(http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}

		request.Host = host
		request.Header.Set("Origin", "https://evil.example")

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		body, _ := io.ReadAll(response.Body)

		return response.StatusCode, string(body), response.Header
	}

	const portalHost = "community.example.com"

	// The portal host reads the portal, and never the application.
	if status, _, _ := call(portalHost, "/api/public/v1/lists"); status != http.StatusOK {
		t.Fatalf("portal lists on the portal host = %d", status)
	}

	for _, path := range []string{"/api/v1/lists", "/api/v1/settings/runtime", "/api/auth/session", "/mcp", "/oauth/token"} {
		status, body, _ := call(portalHost, path)
		if status != http.StatusNotFound || strings.Contains(body, "Roadmap") {
			t.Errorf("%s on the portal host = %d %s, want a neutral 404", path, status, body)
		}
	}

	// Another host keeps the normal application.
	if status, _, _ := call("girdra.example.com", "/api/v1/settings/portal/hosts"); status != http.StatusOK {
		t.Errorf("owner routes on the main host = %d", status)
	}

	// The frontend learns which kind of host it is on, and the proxy which hosts may get a certificate.
	if _, body, _ := call(portalHost, "/api/public/v1/host"); !strings.Contains(body, `"portal":true`) {
		t.Errorf("host on the portal host = %s", body)
	}

	if _, body, _ := call("girdra.example.com", "/api/public/v1/host"); !strings.Contains(body, `"portal":false`) {
		t.Errorf("host on the main host = %s", body)
	}

	_, body, proxyHeader := call("girdra.example.com", "/api/public/v1/proxy/traefik?service=web@docker")
	for _, want := range []string{
		"Host(`community.example.com`)", `"service":"web@docker"`, `"entryPoints":["websecure"]`, `"certResolver":"letsencrypt"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Traefik configuration %s lacks %s", body, want)
		}
	}

	if !strings.Contains(proxyHeader.Get("Content-Type"), "application/json") {
		t.Errorf("Traefik configuration content type = %q", proxyHeader.Get("Content-Type"))
	}

	// A name outside the alphabet cannot be injected in a rule.
	if status, _, _ := call(
		"girdra.example.com",
		"/api/public/v1/proxy/traefik?service=a%60%7C%7CHost%28%60b",
	); status == http.StatusOK {
		t.Errorf("a service name with a backtick was accepted")
	}

	// No cross-origin access and no cookie on the portal answers.
	_, _, portalHeader := call(portalHost, "/api/public/v1/lists")
	if portalHeader.Get("Access-Control-Allow-Origin") != "" || portalHeader.Get("Set-Cookie") != "" {
		t.Errorf("portal answer carries CORS or cookie headers: %v", portalHeader)
	}
}

func TestSavePublicationAcceptsWhatTheSettingsPageSends(t *testing.T) {
	repo := &portalRepository{}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
			Version: 1, UpdatedAt: fixedClock{}.Now(),
		}},
		func(h *Handler) { ConfigurePortal(h, portal.NewService(repo, &portalHosts{}, portalCatalog{})) },
	)
	defer server.Close()

	// The page never sends updatedAt: the server sets it.
	request, err := http.NewRequest(
		http.MethodPut,
		server.URL+"/api/v1/settings/portal/publications",
		strings.NewReader(
			`{"kind":"list","id":"pub","published":true,"statusIds":[],"fieldIds":[],"showDescription":true,"itemTypes":[]}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || len(repo.values) != 1 || !repo.values[0].ShowDescription {
		t.Fatalf("PUT = %d %s (saved: %+v)", response.StatusCode, body, repo.values)
	}

	for _, want := range []string{`"kind":"list"`, `"id":"pub"`, `"updatedAt"`, `"itemPrefixes":[]`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the answer %s lacks %s", body, want)
		}
	}
}

func TestSavePublicationKeepsTheItemPrefixes(t *testing.T) {
	repo := &portalRepository{}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
			Version: 1, UpdatedAt: fixedClock{}.Now(),
		}},
		func(h *Handler) { ConfigurePortal(h, portal.NewService(repo, &portalHosts{}, portalCatalog{})) },
	)
	defer server.Close()

	request, err := http.NewRequest(
		http.MethodPut,
		server.URL+"/api/v1/settings/portal/publications",
		strings.NewReader(
			`{"kind":"list","id":"pub","published":true,"statusIds":[],"fieldIds":[],"showDescription":false,`+
				`"itemTypes":["Bug"],"itemPrefixes":["GIR","TASK"]}`,
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || len(repo.values) != 1 ||
		!slices.Equal(repo.values[0].ItemPrefixes, []string{"GIR", "TASK"}) {
		t.Fatalf("PUT = %d %s (saved: %+v)", response.StatusCode, body, repo.values)
	}

	if !strings.Contains(string(body), `"itemPrefixes":["GIR","TASK"]`) {
		t.Errorf("the answer %s lacks the prefixes", body)
	}
}

type portalViews struct{}

func (portalViews) GetView(_ context.Context, _, id string) (productivity.SavedView, error) {
	views := map[string]productivity.SavedView{
		"shared": {ID: "shared", Name: "Features", Configuration: &productivity.ViewConfiguration{
			Kind:    productivity.ViewBoard,
			ListIDs: []string{"pub"},
			Filters: []productivity.ViewFilter{
				{Field: "title", Operator: "contains", Values: []string{"FILTER-SECRET"}},
			},
			Columns: []productivity.ViewColumn{{Field: "title"}, {Field: "assignees"}},
		}},
		"private": {ID: "private", Name: "Mine", Configuration: &productivity.ViewConfiguration{
			Kind: productivity.ViewList, ListIDs: []string{"pub"},
		}},
	}
	if view, ok := views[id]; ok {
		return view, nil
	}

	return productivity.SavedView{}, domain.ErrNotFound
}

func TestPublicPortalSharesOnlyTheViewsTheOwnerChose(t *testing.T) {
	repo := &portalRepository{values: []portal.Publication{
		{Kind: portal.KindSpace, ID: "s1", Published: true, ViewIDs: []string{"shared"}},
	}}
	service := portal.NewService(repo, &portalHosts{}, portalCatalog{})
	service.EnableViews(portalViews{})

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
			Version: 1, UpdatedAt: fixedClock{}.Now(),
		}},
		func(h *Handler) { ConfigurePortal(h, service) },
	)
	defer server.Close()

	get := func(path string) (int, string) {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		body, _ := io.ReadAll(response.Body)

		return response.StatusCode, string(body)
	}

	status, body := get("/api/public/v1/lists")
	if status != http.StatusOK || !strings.Contains(body, `"name":"Features"`) || strings.Contains(body, "Mine") ||
		strings.Contains(body, "FILTER-SECRET") || strings.Contains(body, "assignees") {
		t.Fatalf("lists = %d %s: only the shared view, without its filters or unpublished columns", status, body)
	}

	if status, body = get("/api/public/v1/lists/pub/items?view=shared"); status != http.StatusOK ||
		strings.Contains(body, "Dark mode") || !strings.Contains(body, `"total":0`) {
		t.Fatalf("shared view = %d %s, want the filter applied on the server", status, body)
	}

	for _, path := range []string{
		"/api/public/v1/lists/pub/items?view=private",
		"/api/public/v1/lists/pub/items?view=unknown",
		"/api/public/v1/lists/private/items?view=shared",
	} {
		if status, body = get(path); status != http.StatusNotFound || strings.Contains(body, "PRIVATE-TITLE") {
			t.Fatalf("%s = %d %s, want a neutral 404", path, status, body)
		}
	}
}
