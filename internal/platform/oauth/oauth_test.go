package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

type failedClientRevocationRepository struct {
	mcpauth.Repository
	generation uint64
}

func (r *failedClientRevocationRepository) ListAuthorizedClients(
	context.Context,
	string,
	time.Time,
) ([]mcpauth.AuthorizedClient, error) {
	return nil, nil
}

func (r *failedClientRevocationRepository) RevokeClient(
	context.Context,
	string,
	string,
	time.Time,
) error {
	r.generation++

	return errors.New("token archive failed after grant generation advanced")
}

type oauthAuditRepository struct{ events []securityaudit.Event }

func (r *oauthAuditRepository) Create(_ context.Context, value securityaudit.Event) error {
	r.events = append(r.events, value)

	return nil
}

func (r *oauthAuditRepository) List(
	context.Context,
	string,
	securityaudit.Filter,
) ([]securityaudit.Event, error) {
	return r.events, nil
}

func TestClientRevocationFailureIsAuditedWithoutReplacingRepositoryError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repository := &failedClientRevocationRepository{}
	auditRepository := &oauthAuditRepository{}
	handler := &Handler{
		service:       mcpauth.NewService(repository),
		securityAudit: securityaudit.NewService(auditRepository),
	}
	recorder := httptest.NewRecorder()
	requestContext, _ := gin.CreateTestContext(recorder)
	requestContext.Request = httptest.NewRequest(
		http.MethodDelete,
		"/api/auth/mcp-clients/claude",
		nil,
	)
	requestContext.Params = gin.Params{{Key: "id", Value: "claude"}}
	requestContext.Set("user_email", "owner@example.com")

	handler.revokeAuthorizedClient(requestContext)

	if recorder.Code != http.StatusServiceUnavailable ||
		!strings.Contains(recorder.Body.String(), "The access of the MCP client could not be revoked.") {
		t.Fatalf("repository error was hidden: status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	if repository.generation != 1 {
		t.Fatalf("grant generation = %d, want generation increment before archive error", repository.generation)
	}

	if len(auditRepository.events) != 2 ||
		auditRepository.events[0].Outcome != "started" ||
		auditRepository.events[1].Outcome != "failure" {
		t.Fatalf("failed client revocation audit events = %+v", auditRepository.events)
	}
}

func TestConsentPageRendersScopedActionsAndEscapesClient(t *testing.T) {
	var page strings.Builder

	data := map[string]any{
		"Client": `<script>alert("xss")</script>`,
		"Scopes": []string{"girdra.read", "girdra.write", "offline_access"},
		"CSRF":   "csrf-token",
	}
	if err := consent.Execute(&page, data); err != nil {
		t.Fatal(err)
	}

	content := page.String()
	for _, want := range []string{
		"Secure MCP connection",
		"Read your Girdra data",
		"Create and change your Girdra data",
		"Stay connected without asking you again",
		`name="csrf" value="csrf-token"`,
		`name="decision" value="allow"`,
		`name="decision" value="deny"`,
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("consent page does not contain %q", want)
		}
	}

	if strings.Contains(content, `<script>alert("xss")</script>`) ||
		!strings.Contains(content, "&lt;script&gt;") {
		t.Fatal("client value is not escaped")
	}
}

func TestMCPOriginValidation(t *testing.T) {
	base := "https://girdra.example"
	for _, test := range []struct {
		origin string
		want   bool
	}{{"", true}, {base, true}, {base + "/", false}, {"https://evil.example", false}, {"null", false}} {
		if got := validMCPOrigin(test.origin, []string{base}); got != test.want {
			t.Errorf("origin %q: got %v want %v", test.origin, got, test.want)
		}
	}
}

type runtimeRepo struct{ value settings.RuntimeSettings }

func (r *runtimeRepo) Get(
	context.Context,
) (settings.RuntimeSettings, error) {
	return r.value, nil
}

func (r *runtimeRepo) Save(
	_ context.Context,
	v settings.RuntimeSettings,
) (settings.RuntimeSettings, error) {
	if v.Version != r.value.Version {
		return settings.RuntimeSettings{}, domain.ErrConflict
	}

	v.Version++
	r.value = v

	return v, nil
}

type clock struct{}

func (clock) Now() time.Time { return time.Now().UTC() }

type builder struct{}

func (builder) Build(
	context.Context,
	settings.State,
) (any, error) {
	return struct{}{}, nil
}

func TestDiscoveryAndOriginUseHotReloadedSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)

	initial := settings.RuntimeSettings{
		AuthDisabled:              true,
		SessionSecret:             "a secret long enough for runtime settings",
		MCPEnabled:                true,
		MCPPublicBaseURL:          "http://old.example",
		MCPAllowedOrigins:         []string{"http://client.old"},
		MCPCodeTTLSeconds:         120,
		MCPAccessTokenTTLSeconds:  600,
		MCPRefreshTokenTTLSeconds: 3600,
		MCPSessionTimeoutSeconds:  300,
		Version:                   1,
	}
	repo := &runtimeRepo{initial}

	controller := settings.NewController(
		settings.NewService(repo, clock{}),
		builder{},
		zap.NewNop(),
		"development",
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	h := &Handler{runtime: controller}
	router := gin.New()
	router.GET("/.well-known/oauth-authorization-server", h.enabled, h.metadata)
	router.GET(
		"/origin",
		h.enabled,
		h.ValidateMCPOrigin(),
		func(c *gin.Context) { c.Status(204) },
	)

	request := func(path, origin string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()

		r := httptest.NewRequest(http.MethodGet, path, nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}

		router.ServeHTTP(w, r)

		return w
	}
	w := request("/.well-known/oauth-authorization-server", "")

	var metadata map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &metadata); err != nil ||
		metadata["issuer"] != "http://old.example" {
		t.Fatalf("metadata %s %v", w.Body.String(), err)
	}

	if request("/origin", "http://client.old").Code != 204 {
		t.Fatal("initial origin rejected")
	}

	updated := repo.value
	updated.MCPPublicBaseURL = "http://new.example"

	updated.MCPAllowedOrigins = []string{"http://client.new"}
	if _, err := controller.Update(context.Background(), updated); err != nil {
		t.Fatal(err)
	}

	w = request("/.well-known/oauth-authorization-server", "")

	_ = json.Unmarshal(w.Body.Bytes(), &metadata)
	if metadata["issuer"] != "http://new.example" {
		t.Fatalf("stale issuer: %v", metadata["issuer"])
	}

	if request("/origin", "http://client.old").Code != 403 ||
		request("/origin", "http://client.new").Code != 204 {
		t.Fatal("origins were not hot reloaded")
	}

	updated = repo.value

	updated.MCPEnabled = false
	if _, err := controller.Update(context.Background(), updated); err != nil {
		t.Fatal(err)
	}

	if request("/.well-known/oauth-authorization-server", "").Code != 404 {
		t.Fatal("disabled discovery remained available")
	}
}
