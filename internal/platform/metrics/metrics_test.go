package metrics

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"
)

type queueStub struct {
	depths map[string]map[string]int64
	err    error
}

func (s queueStub) QueueDepths(context.Context) (map[string]map[string]int64, error) {
	return s.depths, s.err
}

func enabled(port string) *Registry {
	return New(config.Config{MetricsEnabled: true, MetricsPort: port, Version: "abc1234"})
}

func scrape(t *testing.T, registry *Registry) string {
	t.Helper()

	response := httptest.NewRecorder()
	registry.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != contentType {
		t.Fatalf("status = %d, content type = %q", response.Code, response.Header().Get("Content-Type"))
	}

	return response.Body.String()
}

func wantLines(t *testing.T, content string, lines ...string) {
	t.Helper()

	got := strings.Split(content, "\n")
	for _, line := range lines {
		if !slices.Contains(got, line) {
			t.Errorf("missing line %q in:\n%s", line, content)
		}
	}
}

func TestHTTPMetricsUseRouteTemplatesOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)

	registry := enabled("9090")
	router := gin.New()
	router.Use(registry.HTTP())
	router.GET("/api/v1/items/:id", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.POST("/api/v1/items/:id", func(c *gin.Context) { c.Status(http.StatusConflict) })
	router.GET("/api/v1/events", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Status(http.StatusOK)
	})

	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/items/private-id-1?title=private-title"},
		{http.MethodGet, "/api/v1/items/private-id-2"},
		{http.MethodPost, "/api/v1/items/private-id-2"},
		{http.MethodGet, "/private-path/someone@private.example"},
		{http.MethodGet, "/other-private-path"},
		{"PRIVATEVERB", "/private-path"},
		{http.MethodGet, "/api/v1/events"},
	} {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(request.method, request.path, nil))
	}

	content := scrape(t, registry)
	wantLines(
		t, content,
		`girdra_http_requests_total{route="/api/v1/items/:id",method="GET",status="2xx"} 2`,
		`girdra_http_requests_total{route="/api/v1/items/:id",method="POST",status="4xx"} 1`,
		`girdra_http_requests_total{route="unmatched",method="GET",status="4xx"} 2`,
		`girdra_http_requests_total{route="unmatched",method="OTHER",status="4xx"} 1`,
		`girdra_http_requests_total{route="/api/v1/events",method="GET",status="2xx"} 1`,
		`girdra_http_request_duration_seconds_bucket{route="/api/v1/items/:id",method="GET",le="+Inf"} 2`,
		`girdra_http_request_duration_seconds_count{route="/api/v1/items/:id",method="GET"} 2`,
	)

	if strings.Contains(strings.ToLower(content), "private") {
		t.Fatalf("a label holds request data:\n%s", content)
	}

	if strings.Contains(content, `girdra_http_request_duration_seconds_count{route="/api/v1/events"`) {
		t.Fatal("the duration of a live stream must not count as a latency")
	}
}

func TestLatencyBucketsAreCumulative(t *testing.T) {
	registry := enabled("9090")
	for _, elapsed := range []time.Duration{5 * time.Millisecond, 30 * time.Millisecond, 20 * time.Second} {
		registry.observeRequest("/r", http.MethodGet, http.StatusOK, elapsed, false)
	}

	wantLines(
		t, scrape(t, registry),
		`girdra_http_request_duration_seconds_bucket{route="/r",method="GET",le="0.005"} 1`,
		`girdra_http_request_duration_seconds_bucket{route="/r",method="GET",le="0.025"} 1`,
		`girdra_http_request_duration_seconds_bucket{route="/r",method="GET",le="0.05"} 2`,
		`girdra_http_request_duration_seconds_bucket{route="/r",method="GET",le="10"} 2`,
		`girdra_http_request_duration_seconds_bucket{route="/r",method="GET",le="+Inf"} 3`,
		`girdra_http_request_duration_seconds_sum{route="/r",method="GET"} 20.035`,
	)
}

func TestStatusClassIsBounded(t *testing.T) {
	for status, want := range map[int]string{101: "1xx", 204: "2xx", 503: "5xx", 0: "unknown", 999: "unknown"} {
		if got := statusClass(status); got != want {
			t.Errorf("statusClass(%d) = %q, want %q", status, got, want)
		}
	}
}

func TestPageHoldsQueuesWorkLiveConnectionsAndRuntime(t *testing.T) {
	registry := enabled("9090")
	registry.WithQueues(queueStub{depths: map[string]map[string]int64{"jobs": {"queued": 3, "failed": 0}}})
	registry.WithLiveConnections("sync", func() int { return 2 })
	registry.ExpectJobs([]string{"mail"}, "succeeded", "retried")
	registry.ExpectWebhooks("processed")
	registry.ObserveJob("mail", "succeeded")
	registry.ObserveJob("mail", "succeeded")
	registry.ObserveWebhook("retried")

	content := scrape(t, registry)
	wantLines(
		t, content,
		`girdra_queue_read_success 1`,
		`girdra_queue_entries{queue="jobs",status="failed"} 0`,
		`girdra_queue_entries{queue="jobs",status="queued"} 3`,
		`girdra_live_connections{stream="sync"} 2`,
		`girdra_job_attempts_total{kind="mail",outcome="succeeded"} 2`,
		`girdra_job_attempts_total{kind="mail",outcome="retried"} 0`,
		`girdra_webhook_attempts_total{outcome="processed"} 0`,
		`girdra_webhook_attempts_total{outcome="retried"} 1`,
	)

	for _, name := range []string{
		`girdra_build_info{version="abc1234",`, "go_goroutines ", "go_sched_gomaxprocs_threads ",
		"go_memstats_heap_alloc_bytes ", "go_memstats_sys_bytes ", "go_memstats_alloc_bytes_total ",
		"go_gc_cycles_total ", "process_start_time_seconds ",
	} {
		if !strings.Contains(content, "\n"+name) {
			t.Errorf("missing %q", name)
		}
	}
}

func TestQueueFailureKeepsTheOtherMetrics(t *testing.T) {
	registry := enabled("9090")
	registry.WithQueues(queueStub{err: errors.New("mongodb://internal-host refused")})

	content := scrape(t, registry)
	wantLines(t, content, `girdra_queue_read_success 0`)

	if strings.Contains(content, "girdra_queue_entries") || strings.Contains(content, "internal-host") {
		t.Fatalf("unexpected queue content:\n%s", content)
	}

	if !strings.Contains(content, "go_goroutines") {
		t.Fatal("the other metrics must stay available")
	}
}

func TestPageFollowsTheTextFormat(t *testing.T) {
	registry := enabled("9090")
	registry.WithQueues(queueStub{depths: map[string]map[string]int64{"jobs": {"queued": 1}}})
	registry.observeRequest("quote\" back\\slash\nline", http.MethodGet, http.StatusOK, time.Millisecond, false)

	comment := regexp.MustCompile(`^# (HELP [a-z_]+ .+|TYPE [a-z_]+ (counter|gauge|histogram))$`)
	label := `[a-z_]+="(?:[^"\\]|\\["\\n])*"`
	sample := regexp.MustCompile(`^[a-z_]+(?:\{` + label + `(?:,` + label + `)*\})? \S+$`)

	content := scrape(t, registry)
	if !strings.HasSuffix(content, "\n") {
		t.Fatal("the page must end with a new line")
	}

	for line := range strings.Lines(content) {
		line = strings.TrimSuffix(line, "\n")
		if !comment.MatchString(line) && !sample.MatchString(line) {
			t.Errorf("invalid line %q", line)
		}
	}
}

func TestDisabledMetricsOpenNothing(t *testing.T) {
	registry := New(config.Config{MetricsPort: "9090"})
	if registry != nil {
		t.Fatal("no registry is expected when metrics are disabled")
	}

	// An occupied port proves that nothing tries to listen.
	port := occupiedPort(t)
	lifecycle := fxtest.NewLifecycle(t)
	Run(lifecycle, New(config.Config{MetricsPort: port}), zap.NewNop())
	lifecycle.RequireStart().RequireStop()
}

func TestRunServesOnItsOwnPortAndStops(t *testing.T) {
	listener := listen(t)
	port := portOf(t, listener)
	_ = listener.Close()

	lifecycle := fxtest.NewLifecycle(t)
	Run(lifecycle, enabled(port), zap.NewNop())
	lifecycle.RequireStart()

	response, err := http.Get("http://127.0.0.1:" + port + "/metrics")
	if err != nil {
		t.Fatal(err)
	}

	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()

	if err != nil || !strings.Contains(string(body), "girdra_build_info") {
		t.Fatalf("body = %q, error = %v", body, err)
	}

	lifecycle.RequireStop()

	if response, err := http.Get("http://127.0.0.1:" + port + "/metrics"); err == nil {
		_ = response.Body.Close()

		t.Fatal("the metrics server must stop with the application")
	}
}

func TestRunReportsAPortConflict(t *testing.T) {
	port := occupiedPort(t)

	lifecycle := fxtest.NewLifecycle(t)
	Run(lifecycle, enabled(port), zap.NewNop())

	err := lifecycle.Start(t.Context())
	if err == nil {
		t.Fatal("the start must fail")
	}

	for _, want := range []string{"port " + port, "METRICS_PORT", "in use"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

// The web image proxies the public port of the API only: neither another port
// nor a metrics location may appear in its configuration.
func TestWebImageNeverRoutesMetrics(t *testing.T) {
	raw, err := os.ReadFile("../../../frontend/nginx.conf.template")
	if err != nil {
		t.Fatal(err)
	}

	content := string(raw)
	if strings.Contains(strings.ToLower(content), "metrics") {
		t.Fatal("the web server must not mention metrics")
	}

	servers := regexp.MustCompile(`(?m)^\s*server\s+\S+:(\d+)`).FindAllStringSubmatch(content, -1)
	if len(servers) != 1 || servers[0][1] != "8080" {
		t.Fatalf("upstream servers = %v, want the public API port only", servers)
	}

	targets := regexp.MustCompile(`proxy_pass\s+(\S+);`).FindAllStringSubmatch(content, -1)
	if len(targets) == 0 {
		t.Fatal("no proxied location found")
	}

	for _, target := range targets {
		if target[1] != "http://girdra_api" && target[1] != "http://girdra_api/health" {
			t.Errorf("unexpected proxy target %q", target[1])
		}
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()

	listener, err := net.Listen("tcp", ":0") //nolint:gosec // The test occupies the same address as the server.
	if err != nil {
		t.Fatal(err)
	}

	return listener
}

func portOf(t *testing.T, listener net.Listener) string {
	t.Helper()

	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("unexpected address %v", listener.Addr())
	}

	return strconv.Itoa(address.Port)
}

func occupiedPort(t *testing.T) string {
	t.Helper()

	listener := listen(t)
	t.Cleanup(func() { _ = listener.Close() })

	return portOf(t, listener)
}
