package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/portal"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/visitor"
)

type visitorMemory struct {
	visitors map[string]visitor.Visitor
	sessions map[string]visitor.Session
}

func newVisitorMemory() *visitorMemory {
	return &visitorMemory{visitors: map[string]visitor.Visitor{}, sessions: map[string]visitor.Session{}}
}

func (m *visitorMemory) Upsert(_ context.Context, value visitor.Visitor) (visitor.Visitor, error) {
	for id, existing := range m.visitors {
		if existing.ProviderID == value.ProviderID {
			existing.Login = value.Login
			m.visitors[id] = existing

			return existing, nil
		}
	}

	m.visitors[value.ID] = value

	return value, nil
}

func (m *visitorMemory) Get(_ context.Context, id string) (visitor.Visitor, error) {
	value, ok := m.visitors[id]
	if !ok {
		return visitor.Visitor{}, domain.ErrNotFound
	}

	return value, nil
}

func (m *visitorMemory) List(context.Context) ([]visitor.Visitor, error) {
	out := []visitor.Visitor{}
	for _, value := range m.visitors {
		out = append(out, value)
	}

	return out, nil
}

func (m *visitorMemory) SetBlocked(_ context.Context, id string, blocked bool) error {
	value := m.visitors[id]
	value.Blocked = blocked
	m.visitors[id] = value

	return nil
}

func (m *visitorMemory) CreateSession(_ context.Context, value visitor.Session) error {
	m.sessions[value.TokenHash] = value

	return nil
}

func (m *visitorMemory) FindSession(_ context.Context, hash string) (visitor.Session, error) {
	value, ok := m.sessions[hash]
	if !ok {
		return visitor.Session{}, domain.ErrNotFound
	}

	return value, nil
}

func (m *visitorMemory) DeleteSession(_ context.Context, hash string) error {
	delete(m.sessions, hash)

	return nil
}

func (m *visitorMemory) DeleteSessionsOf(_ context.Context, id string) error {
	for hash, session := range m.sessions {
		if session.VisitorID == id {
			delete(m.sessions, hash)
		}
	}

	return nil
}

const (
	visitorPortalHost = "community.example.com"
	visitorAppHost    = "girdra.example.com"
)

type visitorHarness struct {
	t      *testing.T
	server *httptest.Server
	client *http.Client
	gitHub *httptest.Server
	repo   *visitorMemory
	portal *portal.Service
	pubs   *portalRepository
}

func newVisitorHarness(t *testing.T, clientID string) *visitorHarness {
	t.Helper()

	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/oauth/access_token":
			_ = r.ParseForm()
			if r.PostForm.Get("client_secret") != "the-secret" || r.PostForm.Get("code") != "good-code" {
				_, _ = w.Write([]byte(`{"error":"bad_verification_code"}`))

				return
			}

			_, _ = w.Write([]byte(`{"access_token":"gho_token"}`))
		case "/user":
			_, _ = w.Write([]byte(`{"id":42,"login":"octocat","email":"private@example.com"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(gitHub.Close)

	repo := newVisitorMemory()
	hosts := &portalHosts{names: []string{visitorPortalHost}}
	pubs := &portalRepository{}
	service := portal.NewService(pubs, hosts, portalCatalog{})
	server := testRouterWithRuntime(
		t, &memoryPurchases{}, config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
			Version: 1, UpdatedAt: fixedClock{}.Now(),
		}},
		func(h *Handler) {
			h.githubAPIBaseURL, h.githubOAuthBaseURL = gitHub.URL, gitHub.URL
			ConfigurePortal(h, service)
			ConfigureVisitors(h, visitor.NewService(repo), config.Config{
				Environment: "development", PortalGitHubClientID: clientID, PortalGitHubClientSecret: "the-secret",
			})
		},
	)
	t.Cleanup(server.Close)

	return &visitorHarness{
		t:      t,
		server: server,
		gitHub: gitHub,
		repo:   repo,
		portal: service,
		pubs:   pubs,
		client: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (h *visitorHarness) do(method, host, path, body string, cookies ...*http.Cookie) *http.Response {
	h.t.Helper()

	request, err := http.NewRequest(method, h.server.URL+path, strings.NewReader(body))
	if err != nil {
		h.t.Fatal(err)
	}

	request.Host = host
	request.Header.Set("Content-Type", "application/json")

	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}

	response, err := h.client.Do(request)
	if err != nil {
		h.t.Fatal(err)
	}

	h.t.Cleanup(func() { _ = response.Body.Close() })

	return response
}

func (h *visitorHarness) get(host, path string, cookies ...*http.Cookie) *http.Response {
	h.t.Helper()

	return h.do(http.MethodGet, host, path, "", cookies...)
}

func (h *visitorHarness) me(host string, cookies ...*http.Cookie) map[string]any {
	h.t.Helper()

	var body map[string]any
	if err := json.NewDecoder(h.get(host, "/api/public/v1/me", cookies...).Body).Decode(&body); err != nil {
		h.t.Fatal(err)
	}

	return body
}

func (h *visitorHarness) callback(state *http.Cookie, code string) *http.Response {
	h.t.Helper()

	nonce, _, _ := strings.Cut(state.Value, ".")

	return h.get(
		visitorPortalHost,
		"/api/public/v1/auth/github/callback?code="+code+"&state="+url.QueryEscape(nonce),
		state,
	)
}

// signIn runs the whole flow and returns the session cookie.
func (h *visitorHarness) signIn() *http.Cookie {
	h.t.Helper()

	login := h.get(visitorPortalHost, "/api/public/v1/auth/github/login")

	state := cookieNamed(login, visitorStateCookie)
	if state == nil {
		h.t.Fatal("no state cookie")
	}

	session := cookieNamed(h.callback(state, "good-code"), visitorSessionCookie)
	if session == nil {
		h.t.Fatal("no session cookie")
	}

	return session
}

func cookieNamed(response *http.Response, name string) *http.Cookie {
	for _, cookie := range response.Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}

	return nil
}

func TestPortalVisitorLoginGoesToGitHubWithoutScope(t *testing.T) {
	h := newVisitorHarness(t, "the-client")

	if body := h.me(visitorPortalHost); body["signInAvailable"] != true || body["visitor"] != nil {
		t.Fatalf("anonymous portal /me = %v", body)
	}

	// The sign-in exists on the portal host only.
	if body := h.me(visitorAppHost); body["signInAvailable"] != false {
		t.Fatalf("/me on the application host = %v", body)
	}

	if status := h.get(visitorAppHost, "/api/public/v1/auth/github/login").StatusCode; status != http.StatusNotFound {
		t.Fatalf("login on the application host = %d", status)
	}

	login := h.get(visitorPortalHost, "/api/public/v1/auth/github/login?returnTo=/portal/items/i1")
	if login.StatusCode != http.StatusFound {
		t.Fatalf("login = %d", login.StatusCode)
	}

	target, _ := url.Parse(login.Header.Get("Location"))
	if !strings.HasPrefix(login.Header.Get("Location"), h.gitHub.URL+"/login/oauth/authorize") ||
		target.Query().Get("client_id") != "the-client" || target.Query().Get("scope") != "" ||
		target.Query().Get("redirect_uri") != "http://"+visitorPortalHost+"/api/public/v1/auth/github/callback" {
		t.Fatalf("authorize URL = %s", login.Header.Get("Location"))
	}

	state := cookieNamed(login, visitorStateCookie)
	if state == nil || !state.HttpOnly || state.Path != "/api/public/v1/auth" || state.Domain != "" ||
		strings.HasPrefix(state.Value, target.Query().Get("state")+".") == false {
		t.Fatalf("state cookie = %+v", state)
	}
}

func TestPortalVisitorCallbackOpensASessionOnlyForAValidExchange(t *testing.T) {
	h := newVisitorHarness(t, "the-client")
	login := h.get(visitorPortalHost, "/api/public/v1/auth/github/login?returnTo=/portal/items/i1")
	state := cookieNamed(login, visitorStateCookie)
	nonce, _, _ := strings.Cut(state.Value, ".")

	for name, response := range map[string]*http.Response{
		"wrong state":    h.get(visitorPortalHost, "/api/public/v1/auth/github/callback?code=good-code&state=forged", state),
		"no cookie":      h.get(visitorPortalHost, "/api/public/v1/auth/github/callback?code=good-code&state="+nonce),
		"refused code":   h.callback(state, "bad"),
		"user cancelled": h.get(visitorPortalHost, "/api/public/v1/auth/github/callback?error=access_denied&state="+nonce, state),
	} {
		if response.StatusCode != http.StatusFound || cookieNamed(response, visitorSessionCookie) != nil ||
			!strings.Contains(response.Header.Get("Location"), "signin=") {
			t.Errorf("%s: %d %s %v", name, response.StatusCode, response.Header.Get("Location"), response.Cookies())
		}
	}

	done := h.callback(state, "good-code")
	session := cookieNamed(done, visitorSessionCookie)

	if done.Header.Get("Location") != "/portal/items/i1" || session == nil || !session.HttpOnly ||
		session.Path != "/api/public/v1" || session.Domain != "" || session.Value == "" {
		t.Fatalf("callback = %d %s %+v", done.StatusCode, done.Header.Get("Location"), session)
	}

	for _, stored := range h.repo.visitors {
		if stored.Login != "octocat" || strings.Contains(stored.AvatarURL, "private") {
			t.Fatalf("stored visitor = %+v", stored)
		}
	}

	if _, stored := h.repo.sessions[session.Value]; stored || len(h.repo.visitors) != 1 {
		t.Fatal("the cookie value is stored as is, or the visitor is not unique")
	}

	visitorBody, _ := h.me(visitorPortalHost, session)["visitor"].(map[string]any)
	if visitorBody["login"] != "octocat" || visitorBody["id"] == "" {
		t.Fatalf("/me with a session = %v", visitorBody)
	}
}

func TestPortalVisitorBlockedByTheOwnerLosesItsSessionAtOnce(t *testing.T) {
	h := newVisitorHarness(t, "the-client")
	session := h.signIn()

	var id string
	for id = range h.repo.visitors {
	}

	block := func(blocked string) int {
		return h.do(
			http.MethodPut,
			visitorAppHost,
			"/api/v1/settings/portal/visitors/"+id,
			`{"blocked":`+blocked+`}`,
		).StatusCode
	}

	if status := block("true"); status != http.StatusOK {
		t.Fatalf("block = %d", status)
	}

	if body := h.me(visitorPortalHost, session); body["visitor"] != nil {
		t.Fatalf("a blocked visitor keeps its session: %v", body)
	}

	login := h.get(visitorPortalHost, "/api/public/v1/auth/github/login")

	again := h.callback(cookieNamed(login, visitorStateCookie), "good-code")
	if !strings.Contains(again.Header.Get("Location"), "signin=blocked") ||
		cookieNamed(again, visitorSessionCookie) != nil {
		t.Fatalf("blocked sign-in = %s %v", again.Header.Get("Location"), again.Cookies())
	}

	if status := block("false"); status != http.StatusOK {
		t.Fatalf("unblock = %d", status)
	}

	// The owner routes of the portal are not reachable from the portal host.
	if status := h.get(
		visitorPortalHost,
		"/api/v1/settings/portal/visitors",
	).StatusCode; status != http.StatusNotFound {
		t.Fatalf("owner visitors on the portal host = %d", status)
	}
}

func TestPortalVisitorSignOutClosesTheSession(t *testing.T) {
	h := newVisitorHarness(t, "the-client")
	session := h.signIn()

	signOut := h.do(http.MethodPost, visitorPortalHost, "/api/public/v1/auth/signout", "", session)
	if signOut.StatusCode != http.StatusNoContent || h.me(visitorPortalHost, session)["visitor"] != nil {
		t.Fatalf("sign out = %d", signOut.StatusCode)
	}
}

func TestPortalVisitorReturnsOnlyToThePortal(t *testing.T) {
	h := newVisitorHarness(t, "the-client")

	for _, returnTo := range []string{"//evil.example", "https://evil.example", "/\\evil.example"} {
		login := h.get(visitorPortalHost, "/api/public/v1/auth/github/login?returnTo="+url.QueryEscape(returnTo))

		done := h.callback(cookieNamed(login, visitorStateCookie), "good-code")
		if !strings.HasPrefix(done.Header.Get("Location"), "/portal") {
			t.Errorf("returnTo %q led to %s", returnTo, done.Header.Get("Location"))
		}
	}
}

func TestPortalVisitorSignInIsOffWithoutTheGitHubApp(t *testing.T) {
	h := newVisitorHarness(t, "")

	if body := h.me(visitorPortalHost); body["signInAvailable"] != false {
		t.Fatalf("/me without an OAuth app = %v", body)
	}

	if status := h.get(
		visitorPortalHost,
		"/api/public/v1/auth/github/login",
	).StatusCode; status != http.StatusNotFound {
		t.Fatalf("login without an OAuth app = %d", status)
	}
}
