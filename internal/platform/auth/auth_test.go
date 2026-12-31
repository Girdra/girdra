package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"girdra.dev/girdra/internal/actor"
	"girdra.dev/girdra/internal/domain"
	"girdra.dev/girdra/internal/settings"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"golang.org/x/oauth2"
)

func TestGirdraWriteScopeImpliesRead(t *testing.T) {
	ctx := WithScopes(context.Background(), []string{"girdra.write"})
	if !HasScope(ctx, "girdra.write") || !HasScope(ctx, "girdra.read") {
		t.Fatal("girdra.write doit autoriser lecture et écriture")
	}

	if HasScope(ctx, "admin") {
		t.Fatal("un scope non accordé ne doit pas être autorisé")
	}
}

type authRepo struct{ value settings.RuntimeSettings }

func (r *authRepo) Get(
	context.Context,
) (settings.RuntimeSettings, error) {
	return r.value, nil
}

func (r *authRepo) Save(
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

type authClock struct{}

func (authClock) Now() time.Time { return time.Now().UTC() }

type runtimeBuilder struct{}

func (runtimeBuilder) Build(
	_ context.Context,
	state settings.State,
) (any, error) {
	return &Runtime{
		settings:      state.Settings,
		setupRequired: state.SetupRequired,
		cookies:       newCodec(state.Settings.SessionSecret),
	}, nil
}

func testManager(t *testing.T, value settings.RuntimeSettings) *Manager {
	t.Helper()

	repo := &authRepo{value: value}

	controller := settings.NewController(
		settings.NewService(repo, authClock{}),
		runtimeBuilder{},
		zap.NewNop(),
		"test",
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	return NewManager(controller)
}

func TestCodecRejectsTampering(t *testing.T) {
	codec := newCodec("a secret long enough for secure session cookies")

	encoded, err := codec.encode(
		flow{
			State:     "state",
			Nonce:     "nonce",
			ExpiresAt: time.Now().Add(time.Hour),
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	var decoded flow
	if err = codec.decode(encoded, &decoded); err != nil ||
		decoded.State != "state" {
		t.Fatalf("decode: %+v %v", decoded, err)
	}

	replacement := byte('A')
	if encoded[0] == replacement {
		replacement = 'B'
	}

	if codec.decode(string(replacement)+encoded[1:], &decoded) == nil {
		t.Fatal("tampered cookie was accepted")
	}
}

func TestCurrentSessionReturnsBearerIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)

	value := settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a secret long enough for secure session cookies",
		AppDomain:          "girdra.example",
	}
	manager := testManager(t, value)

	token, _, err := manager.accessToken(
		"owner@example.com",
		"Alex Doe",
		"https://avatar.example/alex",
		time.Now().UTC(),
	)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	router.GET("/session", manager.currentSession)

	request := httptest.NewRequest(http.MethodGet, "/session", nil)
	request.Header.Set("Authorization", "Bearer "+token)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	var body struct {
		Authenticated bool   `json:"authenticated"`
		Email         string `json:"email"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	if response.Code != http.StatusOK || !body.Authenticated ||
		body.Email != "owner@example.com" ||
		body.Name != "Alex Doe" ||
		body.Picture != "https://avatar.example/alex" {
		t.Fatalf(
			"unexpected session response: status=%d body=%+v",
			response.Code,
			body,
		)
	}
}

func TestManagerReadsOneRotatableSnapshotPerRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)

	value := settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a secret long enough for secure session cookies",
		AppDomain:          "girdra.example",
		Version:            1,
		UpdatedAt:          time.Now().UTC(),
	}
	manager := testManager(t, value)

	encoded, _, err := manager.accessToken(
		"owner@example.com",
		"Alex Doe",
		"https://avatar.example/alex",
		time.Now().UTC(),
	)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	router.Use(manager.Middleware())
	router.GET(
		"/private",
		func(c *gin.Context) { c.Status(http.StatusNoContent) },
	)

	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	request.Header.Set("Authorization", "Bearer "+encoded)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("initial bearer token: %d", response.Code)
	}

	rotated := value
	rotated.SessionSecret = "a different secret long enough for cookies"

	rotated.AllowedGoogleEmail = "new@example.com"
	if _, err = manager.controller.Update(context.Background(), rotated); err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodGet, "/private", nil)
	request.Header.Set("Authorization", "Bearer "+encoded)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("old access token survived rotation: %d", response.Code)
	}

	newToken, _, err := manager.accessToken(
		"owner@example.com",
		"Alex Doe",
		"https://avatar.example/alex",
		time.Now().UTC(),
	)
	if err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodGet, "/private", nil)
	request.Header.Set("Authorization", "Bearer "+newToken)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf(
			"token for old allowlisted email was accepted: %d",
			response.Code,
		)
	}
}

func TestMCPLoginPreservesOnlyOAuthAuthorizeReturn(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(
		t,
		settings.RuntimeSettings{
			GoogleClientID:     "client",
			GoogleClientSecret: "secret",
			GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
			AllowedGoogleEmail: "owner@example.com",
			SessionSecret:      "a secret long enough for secure session cookies",
			AppDomain:          "girdra.example",
			Version:            1,
		},
	)
	runtime := manager.runtime()
	runtime.oauth = &oauth2.Config{
		ClientID:    "client",
		RedirectURL: "https://girdra.example/api/auth/callback",
		Endpoint: oauth2.Endpoint{
			AuthURL: "https://accounts.example/authorize",
		},
	}
	nextCalled := false
	router := gin.New()
	router.GET(
		"/oauth/authorize",
		manager.MCPLoginMiddleware(),
		func(c *gin.Context) {
			nextCalled = true

			c.Status(204)
		},
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/oauth/authorize?client_id=c&state=s",
		nil,
	)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusFound {
		t.Fatalf("status %d", res.Code)
	}

	if nextCalled {
		t.Fatal("OAuth handler continued after redirect")
	}

	var encoded string

	for _, cookie := range res.Result().Cookies() {
		if cookie.Name == runtime.cookieName(flowCookie) {
			encoded = cookie.Value
		}
	}

	var pending flow
	if encoded == "" || runtime.cookies.decode(encoded, &pending) != nil {
		t.Fatal("missing encrypted flow")
	}

	if pending.ReturnTo != "/oauth/authorize?client_id=c&state=s" {
		t.Fatalf("return=%q", pending.ReturnTo)
	}

	if validOAuthReturn("https://evil.example/oauth/authorize") ||
		validOAuthReturn("/api/v1/options") {
		t.Fatal("unsafe return accepted")
	}
}

func TestMCPLoginUsesDedicatedSessionCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(
		t,
		settings.RuntimeSettings{
			GoogleClientID:           "client",
			GoogleClientSecret:       "secret",
			GoogleRedirectURL:        "https://girdra.example/api/auth/callback",
			AllowedGoogleEmail:       "owner@example.com",
			SessionSecret:            "a secret long enough for secure session cookies",
			AppDomain:                "girdra.example",
			MCPSessionTimeoutSeconds: 1800,
			Version:                  1,
		},
	)
	runtime := manager.runtime()

	value, err := runtime.cookies.encode(
		mcpSession{
			Email:     "owner@example.com",
			ExpiresAt: time.Now().UTC().Add(time.Minute),
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	router.GET(
		"/oauth/authorize",
		manager.MCPLoginMiddleware(),
		func(c *gin.Context) {
			if got, _ := c.Get("user_email"); got != "owner@example.com" {
				t.Fatalf("user=%v", got)
			}

			c.Status(http.StatusNoContent)
		},
	)

	req := httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	req.AddCookie(&http.Cookie{Name: runtime.cookieName(mcpSessionCookie), Value: value})

	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != http.StatusNoContent {
		t.Fatalf("status %d", res.Code)
	}
}

type oidcMemberDirectory struct{ person actor.Actor }

func (d oidcMemberDirectory) Admit(
	context.Context,
	string,
	string,
	string,
	string,
) (actor.Actor, error) {
	return d.person, nil
}

func (d oidcMemberDirectory) Lookup(context.Context, string, string) (actor.Actor, error) {
	return d.person, nil
}

func (oidcMemberDirectory) RecordOwner(context.Context, string, string, string) error { return nil }

func TestOIDCLoginAllowsAppSessionWithoutOpeningMCPMemberLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(t, settings.RuntimeSettings{
		GoogleClientID: "client", GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a secret long enough for secure session cookies",
		AppDomain:          "girdra.example", MCPSessionTimeoutSeconds: 1800, Version: 1,
	})
	member := actor.Actor{
		Email: "member@example.com", MemberID: "member-01",
		Role: actor.RoleMember, Apps: []string{"chores"},
	}
	manager.SetMemberDirectory(oidcMemberDirectory{person: member})
	runtime := manager.runtime()
	runtime.oauth = &oauth2.Config{
		ClientID: "client", RedirectURL: "https://girdra.example/api/auth/callback",
		Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.example/authorize"},
	}

	value, err := runtime.cookies.encode(mcpSession{
		Email: member.Email, ExpiresAt: time.Now().UTC().Add(time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	router.GET("/oauth/oidc/authorize", manager.OIDCLoginMiddleware(), func(c *gin.Context) {
		person, ok := actor.From(c.Request.Context())
		if !ok || person.Email != member.Email || len(person.Apps) != 1 || person.Apps[0] != "chores" {
			t.Errorf("OIDC actor = %#v, authenticated=%t", person, ok)
		}

		c.Status(http.StatusNoContent)
	})
	router.GET("/oauth/authorize", manager.MCPLoginMiddleware(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/oauth/oidc/authorize", nil)
	//nolint:gosec // G124: a request cookie carries no Secure/HttpOnly/SameSite attribute.
	request.AddCookie(&http.Cookie{Name: runtime.cookieName(oidcSessionCookie), Value: value})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("OIDC authorize status = %d, want 204", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil)
	//nolint:gosec // G124: the OIDC session cookie must not authenticate MCP.
	request.AddCookie(&http.Cookie{Name: runtime.cookieName(oidcSessionCookie), Value: value})

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusFound {
		t.Fatalf("member OIDC cookie widened MCP login: status = %d", response.Code)
	}
}

func TestOIDCAuthorizeRedirectsToGirdraLoginWithEncodedReturn(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(t, settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a sufficiently long session secret for tests",
		AppDomain:          "girdra.example",
	})
	router := gin.New()
	router.GET("/oauth/oidc/authorize", manager.OIDCLoginMiddleware(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	router.GET("/oauth/oidc/credential-grants/consent/:requestId",
		manager.OIDCLoginMiddleware(), func(c *gin.Context) {
			c.Status(http.StatusNoContent)
		})

	request := httptest.NewRequest(
		http.MethodGet,
		"/oauth/oidc/authorize?client_id=chores&state=state",
		nil,
	)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusFound {
		t.Fatalf("unauthenticated authorize status=%d, want 302", response.Code)
	}

	if got, want := response.Header().Get("Location"),
		"/connexion?returnTo=%2Foauth%2Foidc%2Fauthorize%3Fclient_id%3Dchores%26state%3Dstate"; got != want {
		t.Fatalf("login redirect = %q, want %q", got, want)
	}

	request = httptest.NewRequest(http.MethodGet,
		"/oauth/oidc/credential-grants/consent/019b0800-1234-7abc-8def-0123456789ab", nil)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusFound ||
		response.Header().Get("Location") !=
			"/connexion?returnTo=%2Foauth%2Foidc%2Fcredential-grants%2Fconsent%2F019b0800-1234-7abc-8def-0123456789ab" {
		t.Fatalf("credential grant consent login redirect status=%d location=%q",
			response.Code, response.Header().Get("Location"))
	}

	if validOIDCReturn("/oauth/oidc/credential-grants/consent/not-a-uuid") ||
		validOIDCReturn("/oauth/oidc/credential-grants/consent/019b0800-1234-7abc-8def-0123456789ab?x=1") {
		t.Fatal("unsafe credential grant consent return path accepted")
	}
}

func TestGoogleLoginPreservesOnlySameOriginOAuthReturnPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(t, settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a sufficiently long session secret for tests",
		AppDomain:          "girdra.example",
	})
	manager.runtime().oauth = &oauth2.Config{
		ClientID: "client", RedirectURL: "https://girdra.example/api/auth/callback",
		Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.example/authorize"},
	}
	router := gin.New()
	manager.Register(router)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/auth/login?returnTo=%2Foauth%2Foidc%2Fauthorize%3Fclient_id%3Dchores",
		nil,
	)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusFound {
		t.Fatalf("Google login status=%d, want 302", response.Code)
	}

	cookie := response.Result().Cookies()[0]

	var pending flow
	if err := manager.runtime().cookies.decode(cookie.Value, &pending); err != nil {
		t.Fatal(err)
	}

	if pending.ReturnTo != "/oauth/oidc/authorize?client_id=chores" {
		t.Fatalf("Google flow return target=%q", pending.ReturnTo)
	}

	invalid := httptest.NewRequest(
		http.MethodGet,
		"/api/auth/login?returnTo=https%3A%2F%2Fattacker.example",
		nil,
	)
	invalidResponse := httptest.NewRecorder()
	router.ServeHTTP(invalidResponse, invalid)

	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("external login return target status=%d, want 400", invalidResponse.Code)
	}
}

func TestConsentTransactionIsCSRFProtectedAndOneTime(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(
		t,
		settings.RuntimeSettings{
			SessionSecret: "a secret long enough for secure session cookies",
			AppDomain:     "girdra.example",
			AuthDisabled:  true,
			Version:       1,
		},
	)
	start := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(start)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	csrf, err := manager.StartConsent(
		ctx,
		ConsentTransaction{
			ClientID:    "c",
			RedirectURI: "https://client.example/cb",
			Resource:    "https://girdra.example/mcp",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	cookies := start.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing consent cookie")
	}

	consume := func(token string) (ConsentTransaction, error) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(
			http.MethodPost,
			"/oauth/authorize",
			nil,
		)
		c.Request.AddCookie(cookies[0])

		return manager.ConsumeConsent(c, token)
	}
	if _, err = consume("wrong"); err == nil {
		t.Fatal("wrong csrf accepted")
	}

	tx, err := consume(csrf)
	if err != nil || tx.ClientID != "c" {
		t.Fatalf("consume %+v %v", tx, err)
	}
}

func TestBuilderSkipsDiscoveryForDisabledAndSetupModes(t *testing.T) {
	calls := 0

	builder := &Builder{
		loadProvider: func(context.Context, string) (*oidc.Provider, error) {
			calls++

			return nil, nil
		},
	}
	for _, state := range []settings.State{{Settings: settings.RuntimeSettings{AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies"}}, {Settings: settings.RuntimeSettings{SessionSecret: "a secret long enough for secure session cookies"}, SetupRequired: true}} {
		runtime, err := builder.Build(context.Background(), state)
		if err != nil {
			t.Fatal(err)
		}

		built, ok := runtime.(*Runtime)
		if !ok {
			t.Fatalf("Build() returned %T, want *Runtime", runtime)
		}

		if built.oauth != nil {
			t.Fatal("OIDC initialized")
		}
	}

	if calls != 0 {
		t.Fatalf("discovery called %d times", calls)
	}
}
