package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/starter"
	"go.uber.org/zap"
)

// starterMemory is a starter.Repository without concurrency nor rollback.
type starterMemory struct{ state starter.State }

func (m *starterMemory) Get(context.Context, string) (starter.State, error) { return m.state, nil }

func (m *starterMemory) Update(
	ctx context.Context, _ string, change func(context.Context, starter.State) (starter.State, error),
) error {
	state, err := change(ctx, m.state)
	if err == nil {
		m.state = state
	}

	return err
}

func (*starterMemory) ItemHasAdditions(context.Context, string, string) (bool, error) {
	return false, nil
}

func TestSampleDataHTTPRemovesOnlyUntouchedSamples(t *testing.T) {
	handler, repo := organizationHTTPHandler(t)
	owner := "development@local"
	repo.lists["list"] = productivity.OrganizationList{ID: "list", OwnerID: owner, Name: "Tasks", Version: 1}

	for id, version := range map[string]uint64{"untouched": 1, "edited": 2, "mine": 1} {
		repo.items[id] = productivity.Item{
			ID: id, OwnerID: owner, ListID: "list", Type: "Task", Title: id, Version: version,
		}
	}

	memory := &starterMemory{state: starter.State{SampleItems: []starter.SampleItem{
		{ID: "untouched", Version: 1}, {ID: "edited", Version: 1}, {ID: "gone", Version: 1},
	}}}
	ConfigureStarter(handler, starter.NewService(memory, handler.organization, nil, nil, fixedClock{}))

	server := httptest.NewServer(NewRouter(
		config.Config{Environment: "development"}, zap.NewNop(), auth.NewManager(handler.settings), handler,
	))
	defer server.Close()

	url := server.URL + "/api/v1/sample-data"

	if status, body := sendJSON(t, http.MethodGet, url, ""); status != http.StatusOK || body["items"] != 3.0 {
		t.Fatalf("GET = %d %v", status, body)
	}

	status, body := sendJSON(t, http.MethodDelete, url, "")
	if status != http.StatusOK || body["removed"] != 1.0 || body["kept"] != 1.0 {
		t.Fatalf("DELETE = %d %v", status, body)
	}

	for id, archived := range map[string]bool{"untouched": true, "edited": false, "mine": false} {
		if item := repo.items[id]; item.IsArchived() != archived {
			t.Errorf("%s: archived = %t", id, item.IsArchived())
		}
	}

	if status, body = sendJSON(t, http.MethodDelete, url, ""); status != http.StatusOK || body["removed"] != 0.0 {
		t.Fatalf("second DELETE = %d %v", status, body)
	}
}

func TestSampleDataIsReservedToTheOwnerAndAdministrators(t *testing.T) {
	for role, want := range map[actor.Role]bool{
		actor.RoleOwner: true, actor.RoleAdmin: true, actor.RoleMember: false, actor.RoleReader: false,
	} {
		if got := actorMayUse(actor.Actor{Role: role}, http.MethodDelete, "/api/v1/sample-data"); got != want {
			t.Errorf("%s: allowed = %t", role, got)
		}
	}
}
