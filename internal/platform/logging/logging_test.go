package logging

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestAccessLogsErrorMetadataWithoutResponseDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)

	core, recorded := observer.New(zap.InfoLevel)
	logger := zap.New(core)

	router := gin.New()
	router.Use(CorrelationID(), Access(logger))
	router.PUT("/api/v1/patrimonies/test/real-estate", func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{
			"type":   "about:blank",
			"title":  "Unprocessable Entity",
			"status": http.StatusUnprocessableEntity,
			"detail": "invalid entity: real estate details only apply to immobilier patrimonies",
		})
	})

	request, err := http.NewRequest(
		http.MethodPut,
		"/api/v1/patrimonies/test/real-estate",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	recorder := newResponseRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf(
			"status = %d, want %d",
			recorder.Code,
			http.StatusUnprocessableEntity,
		)
	}

	if recorded.Len() != 1 {
		t.Fatalf("log entries = %d, want 1", recorded.Len())
	}

	fields := recorded.All()[0].ContextMap()

	if recorder.Header().Get(correlationIDHeader) == "" {
		t.Fatal("correlation ID response header is missing")
	}

	if fields["correlation_id"] != recorder.Header().Get(correlationIDHeader) {
		t.Fatalf(
			"logged correlation_id = %v, header = %q",
			fields["correlation_id"],
			recorder.Header().Get(correlationIDHeader),
		)
	}

	if fields["error_count"] != int64(1) {
		t.Fatalf("error_count = %v, want 1", fields["error_count"])
	}

	if _, exists := fields["error_detail"]; exists {
		t.Fatal("error details must not be logged")
	}
}

func TestAccessOmitsOAuthQueriesAndRedirectQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)

	core, recorded := observer.New(zap.InfoLevel)
	logger := zap.New(core)
	router := gin.New()
	router.Use(CorrelationID(), Access(logger))
	router.GET("/api/sso/callback", func(c *gin.Context) {
		c.JSON(http.StatusBadRequest, gin.H{
			"type": "about:blank", "title": "invalid",
			"detail":      "provider rejected fake-code-123 with state fake-state-456",
			"redirectUrl": "https://girdra.example/return?code=fake-code-123&state=fake-state-456",
		})
	})

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/sso/callback?code=fake-code-123&state=fake-state-456&token=fake-token-789&code_verifier=fake-verifier-abc",
		nil,
	)
	request.Header.Set("User-Agent", "test-agent")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	entry := recorded.All()[0]
	fields := entry.ContextMap()

	logged := entry.Message + fmt.Sprint(fields)
	for _, secret := range []string{
		"fake-code-123", "fake-state-456", "fake-token-789", "fake-verifier-abc",
	} {
		if strings.Contains(logged, secret) {
			t.Fatalf("log contains sensitive query value %q: %s", secret, logged)
		}
	}

	if fields["method"] != http.MethodGet || fields["path"] != "/api/sso/callback" ||
		fields["status"] != int64(http.StatusBadRequest) || fields["correlation_id"] == "" {
		t.Fatalf("useful request metadata missing: %#v", fields)
	}

	if _, exists := fields["redirect_path"]; exists {
		t.Fatal("response body must not be inspected for redirect data")
	}
}

func TestRecoveryRedactsCalendarTokenPath(t *testing.T) {
	gin.SetMode(gin.TestMode)

	core, recorded := observer.New(zap.ErrorLevel)
	router := gin.New()
	router.Use(CorrelationID(), Recovery(zap.New(core)))
	router.GET("/api/calendar/:file", func(*gin.Context) { panic("test panic") })

	const feedPath = "hcal_deadbeef.ics"

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/calendar/"+feedPath, nil))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}

	if recorded.Len() != 1 {
		t.Fatalf("log entries = %d, want 1", recorded.Len())
	}

	fields := recorded.All()[0].ContextMap()
	if fields["path"] != "/api/calendar/[redacted]" {
		t.Fatalf("recovery path = %v, want redacted path", fields["path"])
	}

	if strings.Contains(fmt.Sprint(fields), feedPath) {
		t.Fatalf("recovery log contains calendar token: %#v", fields)
	}
}

func TestCorrelationIDPreservesSafeIncomingValue(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(CorrelationID())
	router.GET(
		"/health",
		func(c *gin.Context) { c.Status(http.StatusNoContent) },
	)

	request, err := http.NewRequest(http.MethodGet, "/health", nil)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set(correlationIDHeader, "deploy-42:step-1")

	recorder := newResponseRecorder()
	router.ServeHTTP(recorder, request)

	if got := recorder.Header().Get(correlationIDHeader); got != "deploy-42:step-1" {
		t.Fatalf("correlation ID = %q, want incoming safe value", got)
	}
}

func TestAccessDoesNotBufferLargeBinaryResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)

	core, recorded := observer.New(zap.InfoLevel)
	router := gin.New()
	router.Use(Access(zap.New(core)))

	payload := bytes.Repeat([]byte{0x7f}, 25<<20)

	router.GET("/attachment", func(c *gin.Context) { c.Data(http.StatusOK, "application/octet-stream", payload) })

	recorder := newResponseRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/attachment", nil))

	if len(recorder.body) != len(payload) {
		t.Fatalf("response bytes = %d, want %d", len(recorder.body), len(payload))
	}

	if got := recorded.All()[0].ContextMap()["bytes"]; got != int64(len(payload)) {
		t.Fatalf("logged bytes = %v, want %d", got, len(payload))
	}
}

func TestAccessPreservesSSEFlush(t *testing.T) {
	gin.SetMode(gin.TestMode)

	core, _ := observer.New(zap.InfoLevel)
	router := gin.New()
	router.Use(Access(zap.New(core)))

	flushed := false

	router.GET("/events", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		c.Writer.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(c.Writer, "data: event\n\n")
		c.Writer.Flush()

		flushed = true
	})
	router.ServeHTTP(newResponseRecorder(), httptest.NewRequest(http.MethodGet, "/events", nil))

	if !flushed {
		t.Fatal("flush did not return to the handler")
	}
}

func TestAccessDoesNotLogJSONErrorBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	core, recorded := observer.New(zap.InfoLevel)
	router := gin.New()
	router.Use(Access(zap.New(core)))
	router.GET("/small", func(c *gin.Context) {
		c.Data(
			http.StatusBadRequest,
			"application/problem+json",
			[]byte(`{"type":"about:blank","detail":"useful detail"}`),
		)
	})
	router.GET("/large", func(c *gin.Context) {
		c.Header("Content-Type", "application/json")
		c.Status(http.StatusBadRequest)
		_, _ = io.WriteString(c.Writer, `{"detail":"`+strings.Repeat("x", 64<<10)+`"}`)
	})

	router.ServeHTTP(newResponseRecorder(), httptest.NewRequest(http.MethodGet, "/small", nil))

	first := recorded.All()[0].ContextMap()
	if _, exists := first["error_detail"]; exists {
		t.Fatalf("problem+json error body was logged: %v", first)
	}

	router.ServeHTTP(newResponseRecorder(), httptest.NewRequest(http.MethodGet, "/large", nil))

	second := recorded.All()[1].ContextMap()
	if second["error_count"] != int64(1) {
		t.Fatalf("oversized error_count = %v, want 1", second["error_count"])
	}

	if _, exists := second["errors"]; exists {
		t.Fatalf("oversized error body was logged: %v", second)
	}
}

func BenchmarkAccessLargeBinaryResponse(b *testing.B) {
	gin.SetMode(gin.TestMode)

	logger := zap.NewNop()
	payload := bytes.Repeat([]byte{0x7f}, 25<<20)
	router := gin.New()
	router.Use(Access(logger))
	router.GET("/attachment", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/octet-stream", payload)
	})

	request := httptest.NewRequest(http.MethodGet, "/attachment", nil)

	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		router.ServeHTTP(&discardResponseWriter{header: make(http.Header)}, request)
	}
}

func BenchmarkLegacyFullBodyCapture(b *testing.B) {
	payload := bytes.Repeat([]byte{0x7f}, 25<<20)
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		var body bytes.Buffer

		_, _ = body.Write(payload)
	}
}

type discardResponseWriter struct {
	header http.Header
}

func (w *discardResponseWriter) Header() http.Header             { return w.header }
func (w *discardResponseWriter) WriteHeader(int)                 {}
func (w *discardResponseWriter) Write(value []byte) (int, error) { return len(value), nil }

func newResponseRecorder() *responseRecorder {
	return &responseRecorder{header: make(http.Header)}
}

type responseRecorder struct {
	header http.Header
	body   []byte
	Code   int
}

func (r *responseRecorder) Header() http.Header { return r.header }

func (r *responseRecorder) Write(value []byte) (int, error) {
	if r.Code == 0 {
		r.Code = http.StatusOK
	}

	r.body = append(r.body, value...)

	return len(value), nil
}

func (r *responseRecorder) WriteHeader(status int) { r.Code = status }

func TestProductionLogsAreJSON(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "log")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	stderr := os.Stderr
	os.Stderr = file

	defer func() { os.Stderr = stderr }()

	logger, err := NewLogger(fxtest.NewLifecycle(t), config.Config{Environment: "production"})
	if err != nil {
		t.Fatal(err)
	}

	logger.Info("started", zap.String("address", ":8080"))

	raw, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}

	var entry map[string]any
	if err := json.Unmarshal(raw, &entry); err != nil || entry["msg"] != "started" || entry["address"] != ":8080" {
		t.Fatalf("log = %q, error = %v", raw, err)
	}
}

func TestAccessLogsTheCausesOfServerErrorsOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)

	core, recorded := observer.New(zap.InfoLevel)
	router := gin.New()
	router.Use(Access(zap.New(core)))
	router.GET("/broken", func(c *gin.Context) {
		_ = c.Error(errors.New("storage refused the upload"))
		c.Status(http.StatusInternalServerError)
	})
	router.GET("/invalid", func(c *gin.Context) {
		_ = c.Error(errors.New("bad input"))
		c.Status(http.StatusBadRequest)
	})

	router.ServeHTTP(newResponseRecorder(), httptest.NewRequest(http.MethodGet, "/invalid", nil))

	if got := recorded.FilterMessage("HTTP server error").Len(); got != 0 {
		t.Fatalf("a 4xx logged %d server errors", got)
	}

	router.ServeHTTP(newResponseRecorder(), httptest.NewRequest(http.MethodGet, "/broken", nil))

	entries := recorded.FilterMessage("HTTP server error").All()
	if len(entries) != 1 {
		t.Fatalf("server error entries = %d, want 1", len(entries))
	}

	fields := entries[0].ContextMap()

	causes, _ := fields["causes"].([]any)
	if len(causes) != 1 {
		t.Fatalf("causes = %v", fields["causes"])
	}

	if cause, _ := causes[0].(string); cause != "storage refused the upload" {
		t.Fatalf("cause = %q", cause)
	}

	if fields["path"] != "/broken" || fields["status"] != int64(http.StatusInternalServerError) {
		t.Fatalf("fields = %v", fields)
	}
}
