package api

import (
	"context"
	"io"
	"net/http"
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
		func(h *Handler) { ConfigurePortal(h, portal.NewService(repo, portalCatalog{})) },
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
}
