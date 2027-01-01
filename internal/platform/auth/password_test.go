package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/account/accounttest"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
)

const (
	testOwner    = "owner@example.com"
	testMember   = "camille@example.com"
	testPassword = "a long enough password"
	testOrigin   = "https://girdra.example"
)

type recoveryCapture struct{ links chan string }

func (r *recoveryCapture) SendRecoveryLink(_ context.Context, email, link string, _ time.Time) error {
	r.links <- email + " " + link

	return nil
}

// signInFixture is a browser in front of an instance without OIDC provider.
type signInFixture struct {
	t         *testing.T
	manager   *Manager
	accounts  *account.Service
	sessions  *httpRefreshRepository
	directory *fakeDirectory
	inbox     *loginNotificationCapture
	audit     *auditCapture
	recovery  *recoveryCapture
	router    *gin.Engine
	cookies   map[string]*http.Cookie
	address   string
}

func newSignInFixture(t *testing.T, change func(*settings.RuntimeSettings)) *signInFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)

	value := settings.RuntimeSettings{
		AllowedGoogleEmail:       testOwner,
		SessionSecret:            "a secret long enough for secure session cookies",
		AppDomain:                "girdra.example",
		MCPSessionTimeoutSeconds: 600,
		Version:                  1,
	}
	if change != nil {
		change(&value)
	}

	accounts, err := account.NewService(accounttest.NewRepository(), authClock{})
	if err != nil {
		t.Fatal(err)
	}

	f := &signInFixture{
		t: t, accounts: accounts, sessions: &httpRefreshRepository{},
		directory: &fakeDirectory{members: map[string]actor.Actor{
			testMember: {Email: testMember, MemberID: "m1", Role: actor.RoleMember},
		}},
		inbox: &loginNotificationCapture{}, audit: &auditCapture{},
		recovery: &recoveryCapture{links: make(chan string, 4)},
		router:   gin.New(), cookies: map[string]*http.Cookie{}, address: "192.0.2.1",
	}
	f.manager = NewManagerWithRefresh(testManager(t, value).controller, f.sessions)
	f.manager.notifications = f.inbox
	f.manager.securityAudit = securityaudit.NewService(f.audit)
	f.manager.SetMemberDirectory(f.directory)
	f.manager.SetAccounts(accounts, f.recovery)
	f.manager.Register(f.router)

	return f
}

func (f *signInFixture) call(method, path, body string, change ...func(*http.Request)) (int, map[string]any) {
	f.t.Helper()

	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", testOrigin)
	request.RemoteAddr = f.address + ":4000"

	for _, cookie := range f.cookies {
		request.AddCookie(cookie)
	}

	for _, apply := range change {
		apply(request)
	}

	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)

	for _, cookie := range response.Result().Cookies() {
		if cookie.MaxAge < 0 {
			delete(f.cookies, cookie.Name)
		} else {
			f.cookies[cookie.Name] = cookie
		}
	}

	var decoded map[string]any

	_ = json.Unmarshal(response.Body.Bytes(), &decoded)

	return response.Code, decoded
}

func (f *signInFixture) login(email, password string) (int, map[string]any) {
	f.t.Helper()

	return f.call(http.MethodPost, "/api/auth/password/login",
		`{"email":"`+email+`","password":"`+password+`"}`)
}

// bearer signs the requests of the owner in.
func (f *signInFixture) bearer() func(*http.Request) {
	f.t.Helper()

	token, _, err := f.manager.accessToken(testOwner, "", "", time.Now().UTC())
	if err != nil {
		f.t.Fatal(err)
	}

	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

func (f *signInFixture) setPassword(email string) {
	f.t.Helper()

	if err := f.accounts.SetPassword(f.t.Context(), email, testPassword); err != nil {
		f.t.Fatal(err)
	}
}

func (f *signInFixture) active(email string) int {
	f.t.Helper()

	values, err := f.sessions.ListActiveSessions(f.t.Context(), email, time.Now().UTC())
	if err != nil {
		f.t.Fatal(err)
	}

	return len(values)
}

func (f *signInFixture) issue(email string, purpose account.Purpose) string {
	f.t.Helper()

	link, err := f.accounts.IssueLink(f.t.Context(), email, purpose, time.Hour)
	if err != nil {
		f.t.Fatal(err)
	}

	return link.Token
}

func (f *signInFixture) wantStatus(want, got int, body map[string]any) {
	f.t.Helper()

	if got != want {
		f.t.Fatalf("status = %d, want %d: %v", got, want, body)
	}
}

func TestSignInMethods(t *testing.T) {
	f := newSignInFixture(t, nil)

	status, body := f.call(http.MethodGet, "/api/auth/methods", "")
	f.wantStatus(http.StatusOK, status, body)

	provider, _ := body["oidc"].(map[string]any)
	if body["password"] != true || body["passwordRecovery"] != false || provider["enabled"] != false {
		t.Fatalf("methods = %v", body)
	}

	for issuer, name := range map[string]string{
		"": "Google", "https://accounts.google.com": "Google", "https://id.example/realms/home": "id.example",
	} {
		f = newSignInFixture(t, func(v *settings.RuntimeSettings) {
			v.GoogleClientID, v.GoogleClientSecret, v.OIDCIssuer = "client", "secret", issuer
			v.GoogleRedirectURL = testOrigin + "/api/auth/callback"
			v.SMTPHost, v.SMTPFrom = "mail.example", "girdra@example.com"
		})
		_, body = f.call(http.MethodGet, "/api/auth/methods", "")

		provider, _ = body["oidc"].(map[string]any)
		if body["passwordRecovery"] != true || provider["enabled"] != true || provider["name"] != name {
			t.Errorf("issuer %q: methods = %v", issuer, body)
		}
	}
}

func TestPasswordLoginOpensASession(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.setPassword(testOwner)

	status, body := f.login("Owner@Example.com", testPassword)
	f.wantStatus(http.StatusOK, status, body)

	if body["authenticated"] != true || f.active(testOwner) != 1 || len(f.inbox.values) != 1 {
		t.Fatalf("body = %v, sessions = %d, notifications = %d", body, f.active(testOwner), len(f.inbox.values))
	}

	status, body = f.call(http.MethodPost, "/api/auth/refresh", "")
	if status != http.StatusOK || body["accessToken"] == "" {
		t.Fatalf("refresh = %d %v", status, body)
	}

	if status, body = f.login(testOwner, testPassword); status != http.StatusOK || len(f.inbox.values) != 1 {
		t.Fatalf("known device = %d %v, notifications = %d", status, body, len(f.inbox.values))
	}
}

func TestPasswordLoginRefusalsLookTheSame(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.setPassword(testOwner)
	f.setPassword("former@example.com")

	var details []any

	for _, attempt := range [][2]string{
		{testOwner, "not the right password"},
		{"stranger@example.com", testPassword},
		{testMember, testPassword},
		{"former@example.com", testPassword},
	} {
		status, body := f.login(attempt[0], attempt[1])
		f.wantStatus(http.StatusUnauthorized, status, body)

		details = append(details, body["detail"])
	}

	if len(slices.Compact(details)) != 1 {
		t.Fatalf("details = %v", details)
	}

	if len(f.sessions.values) != 0 || len(f.cookies) != 0 {
		t.Fatal("a refused sign-in opened a session")
	}

	for _, event := range f.audit.events {
		if event.Outcome != outcomeFailure || strings.Contains(event.Actor, "stranger") ||
			strings.Contains(event.Resource, testPassword) {
			t.Fatalf("event = %+v", event)
		}
	}
}

func TestPasswordEndpointsRefuseForeignOrigins(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.manager.runtime().production = true
	f.setPassword(testOwner)

	for _, path := range []string{"/login", "/forgot", "/link", "/redeem", ""} {
		for _, origin := range []string{"", "https://evil.example", "http://girdra.example", "http://localhost:5173"} {
			status, body := f.call(http.MethodPost, "/api/auth/password"+path, `{}`,
				f.bearer(), func(r *http.Request) { r.Header.Set("Origin", origin) })
			if status != http.StatusForbidden {
				t.Errorf("%s from %q = %d %v", path, origin, status, body)
			}
		}
	}
}

func TestDevelopmentAcceptsOnlyLoopbackOrigins(t *testing.T) {
	runtime := newSignInFixture(t, nil).manager.runtime()

	for origin, want := range map[string]bool{
		testOrigin: true, "http://localhost:5173": true, "http://127.0.0.1:8080": true,
		"http://localhost:5173/page": false, "http://localhost.evil.example": false, "http://evil.example": false,
	} {
		if got := validSignInOrigin(origin, runtime); got != want {
			t.Errorf("origin %q = %v", origin, got)
		}
	}
}

func TestPasswordLoginLimitsAttemptsWithoutLockingTheOwnerOut(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.setPassword(testOwner)

	if status, body := f.login(testOwner, testPassword); status != http.StatusOK {
		t.Fatalf("login = %d %v", status, body)
	}

	ownerCookies := f.cookies
	f.cookies = map[string]*http.Cookie{}

	for i := range attemptsPerAccount {
		f.address = "198.51.100." + string(rune('1'+i%9))
		if status, body := f.login(testOwner, "guess"); status != http.StatusUnauthorized {
			t.Fatalf("guess %d = %d %v", i, status, body)
		}
	}

	f.address = "203.0.113.9"
	if status, body := f.login(testOwner, testPassword); status != http.StatusTooManyRequests {
		t.Fatalf("guess after the limit = %d %v", status, body)
	}

	f.cookies = ownerCookies
	if status, body := f.login(testOwner, testPassword); status != http.StatusOK {
		t.Fatalf("owner on a known device = %d %v", status, body)
	}

	for range attemptsPerAccount {
		_, _ = f.login(testOwner, "guess")
	}

	if status, _ := f.login(testOwner, testPassword); status != http.StatusTooManyRequests {
		t.Fatalf("a known device must have a limit too: %d", status)
	}
}

func TestPasswordLoginLimitsAttemptsPerNetwork(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.manager.runtime().production = true

	try := func(address, email string) int {
		status, _ := f.call(http.MethodPost, "/api/auth/password/login",
			`{"email":"`+email+`","password":"guess"}`,
			func(r *http.Request) { r.Header.Set("X-Real-IP", address) })

		return status
	}

	for i := range attemptsPerAddress {
		if status := try(
			"2001:db8::"+string(rune('1'+i%9)),
			"user"+string(rune('a'+i))+"@example.com",
		); status != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d", i, status)
		}
	}

	if status := try("2001:db8::ffff", "last@example.com"); status != http.StatusTooManyRequests {
		t.Fatalf("same network = %d", status)
	}

	if status := try("2001:db8:0:1::1", "last@example.com"); status != http.StatusUnauthorized {
		t.Fatalf("other network = %d", status)
	}
}

func TestPasswordLoginReturnsToAuthorizations(t *testing.T) {
	const (
		oidcReturn = "/oauth/oidc/authorize?client_id=x"
		mcpReturn  = "/oauth/authorize?client_id=x"
	)

	for _, test := range []struct{ email, returnTo, redirect, cookie string }{
		{testMember, oidcReturn, oidcReturn, oidcSessionCookie},
		{testOwner, mcpReturn, mcpReturn, mcpSessionCookie},
		{testMember, mcpReturn, "", ""},
	} {
		f := newSignInFixture(t, nil)
		f.setPassword(test.email)

		status, body := f.call(http.MethodPost, "/api/auth/password/login",
			`{"email":"`+test.email+`","password":"`+testPassword+`","returnTo":"`+test.returnTo+`"}`)
		f.wantStatus(http.StatusOK, status, body)

		if redirect, _ := body["redirectTo"].(string); redirect != test.redirect {
			t.Errorf("%s to %s: body = %v", test.email, test.returnTo, body)
		}

		for _, name := range []string{oidcSessionCookie, mcpSessionCookie} {
			if _, ok := f.cookies[f.manager.runtime().cookieName(name)]; ok != (name == test.cookie) {
				t.Errorf("%s to %s: cookie %s = %v", test.email, test.returnTo, name, ok)
			}
		}
	}

	f := newSignInFixture(t, nil)

	status, body := f.call(http.MethodPost, "/api/auth/password/login",
		`{"email":"a@example.com","password":"x","returnTo":"https://evil.example/"}`)
	f.wantStatus(http.StatusBadRequest, status, body)
}

func TestChangePasswordRevokesTheOtherSessions(t *testing.T) {
	f := newSignInFixture(t, nil)
	applications := &oidcSessionDirectoryFixture{sessions: []ActiveSession{{FamilyID: "oidc:s1"}}}
	f.manager.SetOIDCSessionDirectory(applications)
	f.setPassword(testOwner)

	_, _ = f.login(testOwner, testPassword)
	otherBrowser := f.cookies
	f.cookies = map[string]*http.Cookie{}

	_, _ = f.login(testOwner, testPassword)

	if f.active(testOwner) != 2 {
		t.Fatalf("sessions = %d", f.active(testOwner))
	}

	change := func(current, next string) (int, map[string]any) {
		return f.call(http.MethodPost, "/api/auth/password",
			`{"currentPassword":"`+current+`","newPassword":"`+next+`"}`, f.bearer())
	}

	status, body := change("wrong", "another long password")
	f.wantStatus(http.StatusUnprocessableEntity, status, body)

	status, body = change(testPassword, "short")
	f.wantStatus(http.StatusUnprocessableEntity, status, body)

	if f.active(testOwner) != 2 {
		t.Fatal("a refused change closed sessions")
	}

	status, body = change(testPassword, "another long password")
	f.wantStatus(http.StatusNoContent, status, body)

	if f.active(testOwner) != 1 || !slices.Equal(applications.revoked, []string{testOwner + ":s1"}) {
		t.Fatalf("sessions = %d, applications = %v", f.active(testOwner), applications.revoked)
	}

	if status, body = f.call(http.MethodPost, "/api/auth/refresh", ""); status != http.StatusOK {
		t.Fatalf("current browser = %d %v", status, body)
	}

	f.cookies = otherBrowser
	if status, _ = f.call(http.MethodPost, "/api/auth/refresh", ""); status != http.StatusUnauthorized {
		t.Fatalf("other browser = %d", status)
	}

	if status, _ = f.login(testOwner, testPassword); status != http.StatusUnauthorized {
		t.Fatalf("old password = %d", status)
	}
}

func TestFirstPasswordNeedsARecentSignIn(t *testing.T) {
	f := newSignInFixture(t, nil)
	body := `{"newPassword":"` + testPassword + `"}`

	status, answer := f.call(http.MethodPost, "/api/auth/password", body)
	f.wantStatus(http.StatusUnauthorized, status, answer)

	status, answer = f.call(http.MethodPost, "/api/auth/password", body, f.bearer())
	f.wantStatus(http.StatusForbidden, status, answer)

	raw, err := f.manager.issueRefreshToken(
		t.Context(), testOwner, "", "", "", time.Now().UTC(), time.Now().UTC().Add(time.Hour),
	)
	if err != nil {
		t.Fatal(err)
	}

	name := f.manager.runtime().cookieName(refreshCookie)
	f.cookies[name] = &http.Cookie{
		Name: name, Value: raw, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}

	_, answer = f.call(http.MethodGet, "/api/auth/password", "", f.bearer())
	if answer["configured"] != false {
		t.Fatalf("status before = %v", answer)
	}

	status, answer = f.call(http.MethodPost, "/api/auth/password", body, f.bearer())
	f.wantStatus(http.StatusNoContent, status, answer)

	_, answer = f.call(http.MethodGet, "/api/auth/password", "", f.bearer())
	if answer["configured"] != true {
		t.Fatalf("status after = %v", answer)
	}
}

func TestInvitedMemberChoosesAPasswordFromALink(t *testing.T) {
	f := newSignInFixture(t, nil)
	token := f.issue(testMember, account.PurposeInvitation)

	status, body := f.call(http.MethodPost, "/api/auth/password/link", `{"token":"`+token+`"}`)
	if status != http.StatusOK || body["email"] != testMember || body["purpose"] != "invitation" {
		t.Fatalf("link = %d %v", status, body)
	}

	redeem := func(password string) int {
		status, _ := f.call(http.MethodPost, "/api/auth/password/redeem",
			`{"token":"`+token+`","password":"`+password+`"}`)

		return status
	}

	if status = redeem("short"); status != http.StatusUnprocessableEntity {
		t.Fatalf("short password = %d", status)
	}

	if status = redeem(testPassword); status != http.StatusNoContent {
		t.Fatalf("redeem = %d", status)
	}

	if status = redeem(testPassword); status != http.StatusNotFound {
		t.Fatalf("second redeem = %d", status)
	}

	status, body = f.login(testMember, testPassword)
	f.wantStatus(http.StatusOK, status, body)

	for _, event := range f.audit.events {
		if strings.Contains(event.Resource+event.Actor, token) {
			t.Fatalf("the token is in the audit log: %+v", event)
		}
	}
}

func TestLinkOfARevokedMemberIsRefused(t *testing.T) {
	f := newSignInFixture(t, nil)
	token := f.issue(testMember, account.PurposeInvitation)
	delete(f.directory.members, testMember)

	for _, path := range []string{"link", "redeem"} {
		status, body := f.call(http.MethodPost, "/api/auth/password/"+path,
			`{"token":"`+token+`","password":"`+testPassword+`"}`)
		f.wantStatus(http.StatusNotFound, status, body)
	}
}

func TestRecoveryLinkClosesSessionsAndLiftsTheAccountLimit(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.setPassword(testOwner)

	_, _ = f.login(testOwner, testPassword)
	f.cookies = map[string]*http.Cookie{}

	for range attemptsPerAccount {
		_, _ = f.login(testOwner, "guess")
	}

	token := f.issue(testOwner, account.PurposeRecovery)

	status, body := f.call(http.MethodPost, "/api/auth/password/redeem",
		`{"token":"`+token+`","password":"another long password"}`)
	f.wantStatus(http.StatusNoContent, status, body)

	if f.active(testOwner) != 0 {
		t.Fatal("recovery must close the sessions")
	}

	status, body = f.login(testOwner, "another long password")
	f.wantStatus(http.StatusOK, status, body)
}

func TestForgottenPasswordAnswersTheSameForEveryone(t *testing.T) {
	f := newSignInFixture(t, func(v *settings.RuntimeSettings) {
		v.SMTPHost, v.SMTPFrom = "mail.example", "girdra@example.com"
	})

	for _, email := range []string{"stranger@example.com", testMember} {
		status, body := f.call(http.MethodPost, "/api/auth/password/forgot", `{"email":"`+email+`"}`)
		f.wantStatus(http.StatusAccepted, status, body)
	}

	select {
	case sent := <-f.recovery.links:
		if !strings.HasPrefix(sent, testMember+" "+testOrigin+account.PasswordPath+"#") {
			t.Fatalf("sent = %q", sent)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no recovery e-mail")
	}

	select {
	case sent := <-f.recovery.links:
		t.Fatalf("unexpected e-mail: %q", sent)
	case <-time.After(50 * time.Millisecond):
	}

	f = newSignInFixture(t, nil)

	status, body := f.call(http.MethodPost, "/api/auth/password/forgot", `{"email":"`+testOwner+`"}`)
	f.wantStatus(http.StatusConflict, status, body)
}

func TestPasswordChangeNeedsTheAuditLog(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.setPassword(testOwner)
	f.manager.securityAudit = nil

	status, body := f.call(http.MethodPost, "/api/auth/password",
		`{"currentPassword":"`+testPassword+`","newPassword":"another long password"}`, f.bearer())
	f.wantStatus(http.StatusServiceUnavailable, status, body)

	if err := f.accounts.Authenticate(t.Context(), testOwner, testPassword); err != nil {
		t.Fatalf("the password changed: %v", err)
	}
}

func TestPasswordChangeReportsSessionsLeftOpen(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.setPassword(testOwner)
	f.sessions.revokeError = errors.New("database down")

	status, body := f.call(http.MethodPost, "/api/auth/password",
		`{"currentPassword":"`+testPassword+`","newPassword":"another long password"}`, f.bearer())
	f.wantStatus(http.StatusInternalServerError, status, body)

	if body["code"] != message.PasswordSessionsLeft.ID() {
		t.Fatalf("body = %v", body)
	}
}
