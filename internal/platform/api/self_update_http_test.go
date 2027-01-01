package api

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/selfupdate"
	"go.girdra.dev/girdra/internal/settings"
)

type memorySelfUpdate struct{ state selfupdate.State }

func (r *memorySelfUpdate) Load(context.Context) (selfupdate.State, error) { return r.state, nil }

func (r *memorySelfUpdate) SaveRequest(_ context.Context, request selfupdate.Request) error {
	r.state.Request = &request

	return nil
}

func (r *memorySelfUpdate) TouchAgent(_ context.Context, at time.Time) error {
	r.state.AgentSeenAt = at

	return nil
}

func TestUpdateAgentRoutesNeedTheToken(t *testing.T) {
	repo := &memorySelfUpdate{state: selfupdate.State{Request: &selfupdate.Request{
		Version: "v0.6.0", Status: selfupdate.StatusRequested, UpdatedAt: time.Now(),
	}}}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
			Version: 1, UpdatedAt: fixedClock{}.Now(),
		}},
		func(h *Handler) {
			ConfigureSelfUpdate(h, selfupdate.NewService(selfupdate.Options{
				Enabled: true, AgentToken: "agent-secret", CurrentVersion: "0.5.0",
			}, repo))
		},
	)
	defer server.Close()

	call := func(method, path, token, body string) int {
		request, err := http.NewRequest(method, server.URL+path, bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")

		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}

		_ = response.Body.Close()

		return response.StatusCode
	}

	if got := call(http.MethodGet, "/api/agent/updates", "", ""); got != http.StatusUnauthorized {
		t.Fatalf("no token status = %d, want 401", got)
	}

	if got := call(http.MethodGet, "/api/agent/updates", "wrong", ""); got != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", got)
	}

	if got := call(http.MethodGet, "/api/agent/updates", "agent-secret", ""); got != http.StatusOK {
		t.Fatalf("pending status = %d, want 200", got)
	}

	if repo.state.AgentSeenAt.IsZero() {
		t.Fatal("polling did not record the agent")
	}

	if got := call(
		http.MethodPost,
		"/api/agent/updates/report",
		"agent-secret",
		`{"status":"running","message":"backup"}`,
	); got != http.StatusNoContent {
		t.Fatalf("report status = %d, want 204", got)
	}

	if repo.state.Request.Status != selfupdate.StatusRunning {
		t.Fatalf("request = %+v", repo.state.Request)
	}

	if got := call(
		http.MethodPost,
		"/api/agent/updates/report",
		"agent-secret",
		`{"status":"bogus"}`,
	); got != http.StatusUnprocessableEntity {
		t.Fatalf("bogus report status = %d, want 422", got)
	}
}
