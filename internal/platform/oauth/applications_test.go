package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/oidcclient"
	"girdra.dev/girdra/internal/securityaudit"
	"girdra.dev/girdra/internal/settings"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type applicationRepo struct {
	values map[string]oidcclient.Client
}

func (r *applicationRepo) Create(_ context.Context, v oidcclient.Client) error {
	if _, ok := r.values[v.Key]; ok {
		return oidcclient.ErrConflict
	}

	r.values[v.Key] = v

	return nil
}

func (r *applicationRepo) List(context.Context) ([]oidcclient.Client, error) {
	out := []oidcclient.Client{}
	for _, v := range r.values {
		out = append(out, v)
	}

	return out, nil
}

func (r *applicationRepo) Get(_ context.Context, key string) (oidcclient.Client, error) {
	v, ok := r.values[key]
	if !ok {
		return v, oidcclient.ErrNotFound
	}

	return v, nil
}

func (r *applicationRepo) Save(_ context.Context, v oidcclient.Client, version uint64) (oidcclient.Client, error) {
	if r.values[v.Key].Version != version {
		return oidcclient.Client{}, oidcclient.ErrConflict
	}

	v.Version++
	r.values[v.Key] = v

	return v, nil
}

func TestApplicationHTTPIsOwnerOnlyAuditedAndSeparatedFromMCP(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repo := &applicationRepo{values: map[string]oidcclient.Client{}}
	audit := &oauthAuditRepository{}
	settingsRepo := &runtimeRepo{value: settings.RuntimeSettings{
		AuthDisabled: true, SessionSecret: "a sufficiently long session secret",
		AppDomain: "girdra.test", GoogleRedirectURL: "https://girdra.test/api/auth/callback",
		Version: 1,
	}}

	controller := settings.NewController(settings.NewService(settingsRepo, clock{}),
		builder{}, zap.NewNop(), "development")
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	h := &Handler{
		applications: oidcclient.NewService(repo), securityAudit: securityaudit.NewService(audit),
		runtime: controller,
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		role := actor.RoleOwner
		if c.GetHeader("X-Test-Role") == "member" {
			role = actor.RoleMember
		} else if c.GetHeader("X-Test-Role") == "admin" {
			role = actor.RoleAdmin
		}

		c.Set("user_email", "owner@example.com")
		c.Request = c.Request.WithContext(actor.With(c.Request.Context(),
			actor.Actor{Email: "owner@example.com", Role: role}))
	})
	router.POST("/api/auth/oidc-apps", h.ownerApplicationAccess, h.createApplication)
	router.GET("/api/auth/oidc-apps", h.ownerApplicationAccess, h.listApplications)
	router.PUT("/api/auth/oidc-apps/:key", h.ownerApplicationAccess, h.updateApplication)
	router.DELETE("/api/auth/oidc-apps/:key", h.ownerApplicationAccess, h.disableApplication)
	router.PUT("/api/auth/oidc-apps/:key/roles", h.applicationRoleAccess, h.configureApplicationRoles)
	router.PUT("/api/auth/oidc-apps/:key/credential-grant-policy",
		h.ownerApplicationAccess, h.configureCredentialGrantPolicy)

	call := func(method, path, body, origin, role string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Test-Role", role)
		router.ServeHTTP(w, req)

		return w
	}
	body := `{"key":"chores","name":"Chores","redirectUris":["https://chores.example/cb"]}`

	w := call(http.MethodPost, "/api/auth/oidc-apps", body, "https://girdra.test", "")
	if w.Code != http.StatusCreated || strings.Contains(w.Body.String(), "secret") {
		t.Fatalf("create status %d: %s", w.Code, w.Body.String())
	}

	var result oidcclient.Client
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.ID != "app:chores" {
		t.Fatalf("client %+v %v", result, err)
	}

	if call(http.MethodPost, "/api/auth/oidc-apps", body, "https://evil.test", "").Code != 403 ||
		call(http.MethodPost, "/api/auth/oidc-apps", body, "https://girdra.test", "member").Code != 403 ||
		call(http.MethodGet, "/api/auth/oidc-apps", "", "", "member").Code != 403 ||
		call(
			http.MethodPut,
			"/api/auth/oidc-apps/chores/credential-grant-policy",
			`{"maxTtlSeconds":3600,"allowedRpIds":["chores.example"],"allowedClaims":["roles"],"allowedScopes":["openid"],"allowedActions":["credential.bind"],"version":2}`,
			"https://girdra.test",
			"member",
		).Code != 403 ||
		call(http.MethodPut, "/api/auth/oidc-apps/chores/roles",
			`{"applicationRoles":["worker"],"roleMappings":{"member":"worker"},"version":2}`,
			"https://girdra.test", "member").Code != 403 {
		t.Fatal("origin or role guard permitted a request")
	}

	w = call(http.MethodPut, "/api/auth/oidc-apps/chores",
		`{"name":"Chores","redirectUris":["https://chores.example/new"],"version":1}`,
		"https://girdra.test", "")
	if w.Code != 200 {
		t.Fatalf("update status %d: %s", w.Code, w.Body.String())
	}

	w = call(http.MethodPut, "/api/auth/oidc-apps/chores",
		`{"name":"Chores","redirectUris":["https://chores.example/new"],"version":1}`,
		"https://girdra.test", "")
	if w.Code != 409 {
		t.Fatalf("stale version %d", w.Code)
	}

	w = call(
		http.MethodPut,
		"/api/auth/oidc-apps/chores/roles",
		`{"applicationRoles":["worker"],"roleMappings":{"owner":"none","admin":"worker","member":"worker","reader":"none"},"version":2}`,
		"https://girdra.test",
		"admin",
	)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"applicationRoles":["worker"]`) {
		t.Fatalf("configure roles status %d: %s", w.Code, w.Body.String())
	}

	w = call(
		http.MethodPut,
		"/api/auth/oidc-apps/chores/credential-grant-policy",
		`{"maxTtlSeconds":3600,"allowedRpIds":["chores.example"],"allowedClaims":["roles","apps"],"allowedScopes":["openid","apps"],"allowedActions":["credential.bind"],"version":3}`,
		"https://girdra.test",
		"",
	)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"maxTtlSeconds":3600`) ||
		!strings.Contains(w.Body.String(), `"allowedClaims":["roles","apps"]`) ||
		!strings.Contains(w.Body.String(), `"allowedRpIds":["chores.example"]`) ||
		!strings.Contains(w.Body.String(), `"allowedActions":["credential.bind"]`) {
		t.Fatalf("credential grant policy status %d: %s", w.Code, w.Body.String())
	}

	w = call(
		http.MethodPut,
		"/api/auth/oidc-apps/chores/credential-grant-policy",
		`{"maxTtlSeconds":3600,"allowedRpIds":["chores.example"],"allowedClaims":["email"],"allowedScopes":["openid"],"allowedActions":["credential.bind"],"version":4}`,
		"https://girdra.test",
		"",
	)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unsupported credential grant claim status %d: %s", w.Code, w.Body.String())
	}

	w = call(http.MethodDelete, "/api/auth/oidc-apps/chores", `{"version":4}`,
		"https://girdra.test", "")
	if w.Code != 204 {
		t.Fatalf("disable status %d: %s", w.Code, w.Body.String())
	}

	w = call(http.MethodGet, "/api/auth/oidc-apps", "", "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"archivedAt"`) {
		t.Fatalf("list status %d: %s", w.Code, w.Body.String())
	}

	if len(audit.events) != 14 || audit.events[0].Outcome != "started" ||
		audit.events[1].Outcome != "success" || audit.events[5].Outcome != "failure" {
		t.Fatalf("audit: %+v", audit.events)
	}

	for _, event := range audit.events {
		if strings.Contains(event.Resource, "chores") || strings.Contains(event.Resource, "example") {
			t.Fatalf("audit leaks parameters: %+v", event)
		}
	}
}

func TestApplicationOriginAndAuditFailClosed(t *testing.T) {
	for _, origin := range []string{
		"https://girdra.test/", "https://evil.test", "null", "",
		"https://user@girdra.test", "http://girdra.test",
	} {
		if applicationOrigin(origin, "https://girdra.test/api/auth/callback", "girdra.test") {
			t.Errorf("accepted origin %q", origin)
		}
	}

	if !applicationOrigin("https://girdra.test", "https://girdra.test/api/auth/callback", "girdra.test") ||
		!applicationOrigin("http://localhost:5173", "", "") {
		t.Fatal("expected browser origins refused")
	}

	gin.SetMode(gin.TestMode)

	h := &Handler{applications: oidcclient.NewService(&applicationRepo{values: map[string]oidcclient.Client{}})}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(
		`{"key":"chores","name":"Chores","redirectUris":["https://chores.example/cb"]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_email", "owner@example.com")
	h.createApplication(c)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing audit permitted write: %d", w.Code)
	}
}
