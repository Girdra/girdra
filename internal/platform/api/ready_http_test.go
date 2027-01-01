package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/platform/metrics"
	"go.girdra.dev/girdra/internal/settings"
)

type readinessFunc func(context.Context) error

func (f readinessFunc) Ready(ctx context.Context) error { return f(ctx) }

func get(t *testing.T, url string) (int, string) {
	t.Helper()

	response, err := http.Get(url) //nolint:gosec // Address of the test server.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response.StatusCode, string(body)
}

func routerWith(t *testing.T, configure func(*Handler)) *httptest.Server {
	t.Helper()

	server := testRouterWithRuntimeAndQuotes(
		t,
		nil,
		nil,
		config.Config{Environment: "test", Version: "abc1234"},
		settings.State{Settings: settings.RuntimeSettings{AuthDisabled: true, SessionSecret: strings.Repeat("s", 32)}},
		configure,
	)
	t.Cleanup(server.Close)

	return server
}

func TestReadyFollowsTheDatabaseWithoutDetail(t *testing.T) {
	var failure error

	server := routerWith(t, func(h *Handler) {
		ConfigureReadiness(h, readinessFunc(func(ctx context.Context) error {
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) > readyTimeout {
				t.Error("the check must have a short deadline")
			}

			return failure
		}))
	})

	if status, body := get(t, server.URL+"/ready"); status != http.StatusOK || body != `{"status":"ready"}` {
		t.Fatalf("ready = %d %s", status, body)
	}

	failure = errors.New("dial tcp internal-host:27017: connection refused")

	status, body := get(t, server.URL+"/ready")
	if status != http.StatusServiceUnavailable || body != `{"status":"unavailable"}` {
		t.Fatalf("not ready = %d %s", status, body)
	}

	// The container healthcheck keeps its meaning: the process answers.
	if status, body := get(t, server.URL+"/health"); status != http.StatusOK ||
		!strings.Contains(body, `"status":"ok"`) {
		t.Fatalf("health = %d %s", status, body)
	}
}

func TestReadyIsUnavailableWithoutChecker(t *testing.T) {
	if status, _ := get(t, routerWith(t, func(*Handler) {}).URL+"/ready"); status != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", status)
	}
}

func TestPublicPortNeverServesMetrics(t *testing.T) {
	registry := metrics.New(config.Config{MetricsEnabled: true, MetricsPort: "9090"})
	server := routerWith(t, func(h *Handler) { ConfigureHTTPMetrics(h, registry.HTTP()) })

	for _, path := range []string{"/metrics", "/api/metrics", "/api/v1/metrics"} {
		status, body := get(t, server.URL+path)
		if status < http.StatusBadRequest || strings.Contains(body, "girdra_http_requests_total") {
			t.Errorf("%s = %d %s", path, status, body)
		}
	}

	if status, _ := get(t, server.URL+"/health"); status != http.StatusOK {
		t.Fatalf("health = %d", status)
	}

	page := httptest.NewRecorder()
	registry.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if want := `girdra_http_requests_total{route="/health",method="GET",status="2xx"} 1`; !strings.Contains(
		page.Body.String(), want,
	) {
		t.Fatalf("the requests of the router are not measured:\n%s", page.Body)
	}
}

func TestProbesAnswerBeforeTheSetup(t *testing.T) {
	registry := metrics.New(config.Config{MetricsEnabled: true, MetricsPort: "9090"})

	server := testRouterWithRuntime(
		t, nil, config.Config{Environment: "production"}, settings.State{SetupRequired: true},
		func(h *Handler) {
			ConfigureReadiness(h, readinessFunc(func(context.Context) error { return nil }))
			ConfigureHTTPMetrics(h, registry.HTTP())
		},
	)
	defer server.Close()

	for path, want := range map[string]int{
		"/health": http.StatusOK, "/ready": http.StatusOK, "/api/setup": http.StatusOK,
		"/api/v1/settings/runtime": http.StatusServiceUnavailable, "/api/auth/session": http.StatusServiceUnavailable,
	} {
		if status, body := get(t, server.URL+path); status != want {
			t.Errorf("%s = %d %s, want %d", path, status, body, want)
		}
	}
}
