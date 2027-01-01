package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/account/accounttest"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/setup"
	"go.girdra.dev/girdra/internal/starter"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

const lanOrigin = "http://192.168.1.20:8080"

// emptyInstance has no settings until its setup.
type emptyInstance struct{ value *settings.RuntimeSettings }

func (s *emptyInstance) Get(context.Context) (settings.RuntimeSettings, error) {
	if s.value == nil {
		return settings.RuntimeSettings{}, domain.ErrNotFound
	}

	return *s.value, nil
}

func (s *emptyInstance) Save(_ context.Context, value settings.RuntimeSettings) (settings.RuntimeSettings, error) {
	return value, nil
}

func (s *emptyInstance) Install(
	ctx context.Context,
	value settings.RuntimeSettings,
	createOwner func(context.Context) error,
) error {
	if s.value != nil {
		return setup.ErrClosed
	}

	if err := createOwner(ctx); err != nil {
		return err
	}

	value.Version = 1
	s.value = &value

	return nil
}

type noContent struct{}

func (noContent) Install(context.Context, string, starter.Options) (starter.Result, error) {
	return starter.Result{}, nil
}

// newSetupFixture is a browser on the local network, in front of an empty
// production instance that accepts plain HTTP. It returns the logged code.
func newSetupFixture(t *testing.T) (*signInFixture, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	store := &emptyInstance{}
	cfg := config.Config{Environment: "production", AllowInsecureHTTP: true}
	configuration := settings.NewService(store, domain.UTCClock{})

	controller := settings.NewController(configuration, NewBuilder(cfg), zap.NewNop(), cfg.Environment)
	if err := controller.Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}

	accounts, err := account.NewService(accounttest.NewRepository(), domain.UTCClock{})
	if err != nil {
		t.Fatal(err)
	}

	core, logs := observer.New(zapcore.WarnLevel)
	audit := securityaudit.NewService(&auditCapture{})
	service := setup.NewService(
		store,
		accounts,
		configuration,
		controller,
		noContent{},
		audit,
		zap.New(core),
		setup.Options{
			Environment: cfg.Environment, AllowInsecureHTTP: true,
		},
	)

	f := &signInFixture{
		t: t, accounts: accounts, router: gin.New(), cookies: map[string]*http.Cookie{}, address: "192.168.1.50",
	}
	f.manager = NewManagerWithRefresh(controller, &httpRefreshRepository{})
	f.manager.notifications = &loginNotificationCapture{}
	f.manager.securityAudit = audit
	f.manager.SetAccounts(accounts, nil)
	f.manager.SetSetup(service)
	f.manager.Register(f.router)
	service.Open()

	entries := logs.FilterMessageSnippet("setup code").All()
	if len(entries) != 1 {
		t.Fatalf("codes in the log = %d", len(entries))
	}

	return f, entries[0].Message[strings.LastIndex(entries[0].Message, " ")+1:]
}

func setupBody(t *testing.T, change func(*setupInput)) string {
	t.Helper()

	input := setupInput{Email: testOwner, Password: testPassword, PublicAddress: lanOrigin}
	change(&input)

	body, err := json.Marshal(input) //nolint:gosec // G117: the test password.
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

func fromLAN(request *http.Request) { request.Header.Set("Origin", lanOrigin) }

func TestSetupThenSignInOverPlainHTTP(t *testing.T) {
	f, code := newSetupFixture(t)
	valid := setupBody(t, func(input *setupInput) { input.Code = code })
	login := `{"email":"` + testOwner + `","password":"` + testPassword + `"}`

	if status, body := f.call(http.MethodGet, "/api/setup", ""); status != http.StatusOK || body["required"] != true {
		t.Fatalf("status = %d %v", status, body)
	}

	if status, _ := f.call(
		http.MethodPost,
		"/api/auth/password/login",
		login,
		fromLAN,
	); status != http.StatusServiceUnavailable {
		t.Fatalf("sign-in before the setup = %d", status)
	}

	for _, test := range []struct {
		name, body string
		want       int
	}{
		{"no code", setupBody(t, func(*setupInput) {}), http.StatusForbidden},
		{"not JSON", "code", http.StatusBadRequest},
		{"too large", `{"code":"` + strings.Repeat("A", passwordBodyLimit) + `"}`, http.StatusBadRequest},
		{"short password", setupBody(t, func(input *setupInput) {
			input.Code, input.Password = code, "short"
		}), http.StatusUnprocessableEntity},
		{"no address", setupBody(t, func(input *setupInput) {
			input.Code, input.PublicAddress = code, ""
		}), http.StatusUnprocessableEntity},
		{"valid", valid, http.StatusNoContent},
		{"again", valid, http.StatusGone},
	} {
		if status, body := f.call(http.MethodPost, "/api/setup", test.body); status != test.want {
			t.Fatalf("%s = %d %v, want %d", test.name, status, body, test.want)
		}
	}

	if status, body := f.call(http.MethodGet, "/api/setup", ""); status != http.StatusOK || body["required"] != false {
		t.Fatalf("status after the setup = %d %v", status, body)
	}

	if status, _ := f.call(http.MethodPost, "/api/auth/password/login", login); status != http.StatusForbidden {
		t.Fatalf("sign-in from another origin = %d", status)
	}

	if status, body := f.call(http.MethodPost, "/api/auth/password/login", login, fromLAN); status != http.StatusOK {
		t.Fatalf("sign-in = %d %v", status, body)
	}

	for name, cookie := range f.cookies {
		if cookie.Secure || !cookie.HttpOnly {
			t.Errorf("cookie %s: secure = %v, HTTP only = %v", name, cookie.Secure, cookie.HttpOnly)
		}
	}

	if status, body := f.call(http.MethodPost, "/api/auth/refresh", "", fromLAN); status != http.StatusOK ||
		body["accessToken"] == nil {
		t.Fatalf("session = %d %v", status, body)
	}
}

func TestSetupLimitsWrongCodes(t *testing.T) {
	f, code := newSetupFixture(t)
	wrong := setupBody(t, func(input *setupInput) { input.Code = "WRONG" })
	valid := setupBody(t, func(input *setupInput) { input.Code = code })

	for attempt := range attemptsPerAccount {
		if status, _ := f.call(http.MethodPost, "/api/setup", wrong); status != http.StatusForbidden {
			t.Fatalf("attempt %d = %d", attempt, status)
		}
	}

	// The right code gets the same answer, or it could still be guessed.
	if status, _ := f.call(http.MethodPost, "/api/setup", valid); status != http.StatusTooManyRequests {
		t.Fatalf("after too many attempts = %d", status)
	}

	f.address = "192.168.1.51"
	if status, _ := f.call(http.MethodPost, "/api/setup", valid); status != http.StatusNoContent {
		t.Fatalf("another address = %d", status)
	}
}

func TestSetupIsClosedWithoutService(t *testing.T) {
	f := newSignInFixture(t, nil)

	if status, body := f.call(http.MethodGet, "/api/setup", ""); status != http.StatusOK || body["required"] != false {
		t.Fatalf("status = %d %v", status, body)
	}

	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/setup", strings.NewReader("{}")))

	if response.Code != http.StatusGone {
		t.Fatalf("setup = %d", response.Code)
	}
}
