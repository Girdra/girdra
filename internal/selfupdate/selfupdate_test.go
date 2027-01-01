package selfupdate

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type memoryRepository struct {
	state State
}

func (r *memoryRepository) Load(context.Context) (State, error) { return r.state, nil }

func (r *memoryRepository) SaveRequest(_ context.Context, request Request) error {
	r.state.Request = &request

	return nil
}

func (r *memoryRepository) TouchAgent(_ context.Context, at time.Time) error {
	r.state.AgentSeenAt = at

	return nil
}

func releaseServer(t *testing.T, body string, calls *atomic.Int32) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)

		if r.URL.Path != "/repos/Girdra/girdra/releases/latest" {
			http.NotFound(w, r)

			return
		}

		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return server
}

const latestBody = `{"tag_name":"v0.6.0","html_url":"https://example.test/r","prerelease":false,"draft":false}`

func newTestService(t *testing.T, enabled bool, current, body string) (*Service, *memoryRepository, *atomic.Int32) {
	t.Helper()

	var calls atomic.Int32

	server := releaseServer(t, body, &calls)
	repo := &memoryRepository{}
	service := NewService(Options{
		Enabled: enabled, AgentToken: "agent-secret", CurrentVersion: current, APIURL: server.URL,
	}, repo)

	return service, repo, &calls
}

func TestNewerComparesStableVersions(t *testing.T) {
	cases := []struct {
		candidate, current string
		want               bool
	}{
		{"v0.6.0", "0.5.0+abc123", true},
		{"v0.5.0", "0.5.0+abc123", false},
		{"v0.5.0", "0.6.0", false},
		{"v1.0.0", "0.99.99", true},
		{"v0.5.1", "dev", false},
		{"nonsense", "0.5.0", false},
	}

	for _, c := range cases {
		if got := Newer(c.candidate, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.candidate, c.current, got, c.want)
		}
	}
}

func TestDisabledServiceContactsNobodyAndRefusesRequests(t *testing.T) {
	service, _, calls := newTestService(t, false, "0.5.0+abc", latestBody)

	status, err := service.Status(context.Background())
	if err != nil || status.Enabled || status.UpdateAvailable || status.Current != "0.5.0+abc" {
		t.Fatalf("status = %+v, %v", status, err)
	}

	if _, err = service.RequestDeploy(context.Background(), "owner"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("request error = %v, want not found", err)
	}

	if service.AuthorizeAgent("agent-secret") {
		t.Fatal("agent accepted while disabled")
	}

	if calls.Load() != 0 {
		t.Fatalf("release endpoint called %d times while disabled", calls.Load())
	}
}

func TestStatusReportsNewerRelease(t *testing.T) {
	service, _, _ := newTestService(t, true, "0.5.0+abc", latestBody)

	status, err := service.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if !status.UpdateAvailable || status.Latest != "v0.6.0" || status.CheckFailed || !status.AgentConfigured {
		t.Fatalf("status = %+v", status)
	}
}

func TestStatusSeesAReleasePublishedAfterTheFirstCheck(t *testing.T) {
	var (
		mu   sync.Mutex
		body = latestBody
		code = http.StatusOK
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	service := NewService(Options{
		Enabled: true, AgentToken: "agent-secret", CurrentVersion: "0.5.0", APIURL: server.URL,
	}, &memoryRepository{})

	read := func() Status {
		status, err := service.Status(context.Background())
		if err != nil {
			t.Fatal(err)
		}

		return status
	}

	if status := read(); status.Latest != "v0.6.0" {
		t.Fatalf("first status = %+v", status)
	}

	mu.Lock()
	body = `{"tag_name":"v0.7.0","html_url":"https://example.test/r2","prerelease":false,"draft":false}`
	mu.Unlock()

	if status := read(); status.Latest != "v0.7.0" || !status.UpdateAvailable {
		t.Fatalf("a new release is not seen at once: %+v", status)
	}

	// GitHub cannot be reached: the last known release stays, and the check is not reported as failed.
	mu.Lock()
	code = http.StatusForbidden
	mu.Unlock()

	if status := read(); status.Latest != "v0.7.0" || !status.UpdateAvailable {
		t.Fatalf("the last known release is lost: %+v", status)
	}
}

func TestStatusIgnoresPrereleaseAndFailures(t *testing.T) {
	service, _, _ := newTestService(t, true, "0.5.0", `{"tag_name":"v0.7.0-rc.1","prerelease":true}`)

	status, err := service.Status(context.Background())
	if err != nil || status.UpdateAvailable || !status.CheckFailed {
		t.Fatalf("status = %+v, %v", status, err)
	}
}

func TestRequestDeployLifecycle(t *testing.T) {
	service, repo, _ := newTestService(t, true, "0.5.0+abc", latestBody)
	ctx := context.Background()

	status, err := service.RequestDeploy(ctx, "owner@example.test")
	if err != nil || status.Request == nil || status.Request.Status != StatusRequested ||
		status.Request.Version != "v0.6.0" || status.Request.RequestedBy != "owner@example.test" {
		t.Fatalf("request = %+v, %v", status.Request, err)
	}

	if _, err = service.RequestDeploy(ctx, "owner"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second request error = %v, want conflict", err)
	}

	pending, err := service.Pending(ctx)
	if err != nil || pending == nil || pending.Version != "v0.6.0" || repo.state.AgentSeenAt.IsZero() {
		t.Fatalf("pending = %+v, %v, seen %v", pending, err, repo.state.AgentSeenAt)
	}

	if err = service.Report(ctx, StatusRunning, "backup"); err != nil {
		t.Fatal(err)
	}

	if again, _ := service.Pending(ctx); again != nil {
		t.Fatalf("running request still pending: %+v", again)
	}

	if err = service.Report(ctx, "bogus", ""); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("bogus status error = %v", err)
	}

	if err = service.Report(ctx, StatusFailed, "health check failed"); err != nil {
		t.Fatal(err)
	}

	if repo.state.Request.Status != StatusFailed || repo.state.Request.Message != "health check failed" {
		t.Fatalf("stored request = %+v", repo.state.Request)
	}

	if _, err = service.RequestDeploy(ctx, "owner"); err != nil {
		t.Fatalf("new request after failure: %v", err)
	}
}

func TestRequestDeployNeedsNewerReleaseAndAgent(t *testing.T) {
	current, _, _ := newTestService(t, true, "0.6.0+abc", latestBody)
	if _, err := current.RequestDeploy(context.Background(), "owner"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("up to date error = %v, want conflict", err)
	}

	noAgent, _, _ := newTestService(t, true, "0.5.0", latestBody)
	noAgent.options.AgentToken = ""

	if _, err := noAgent.RequestDeploy(context.Background(), "owner"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("no agent error = %v, want invalid", err)
	}
}

func TestStaleRequestCanBeReplaced(t *testing.T) {
	service, repo, _ := newTestService(t, true, "0.5.0", latestBody)
	old := time.Now().Add(-2 * time.Hour)
	repo.state.Request = &Request{Version: "v0.6.0", Status: StatusRunning, RequestedAt: old, UpdatedAt: old}

	if _, err := service.RequestDeploy(context.Background(), "owner"); err != nil {
		t.Fatalf("stale request not replaced: %v", err)
	}
}

func TestAuthorizeAgentComparesToken(t *testing.T) {
	service, _, _ := newTestService(t, true, "0.5.0", latestBody)

	if !service.AuthorizeAgent("agent-secret") || service.AuthorizeAgent("other") || service.AuthorizeAgent("") {
		t.Fatal("token check is wrong")
	}
}
