package setup

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/account/accounttest"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/starter"
)

const (
	testEmail    = "owner@example.com"
	testPassword = "a long enough password"
)

// memoryStore holds the settings for both the setup and the controller.
type memoryStore struct{ value *settings.RuntimeSettings }

func (s *memoryStore) Get(context.Context) (settings.RuntimeSettings, error) {
	if s.value == nil {
		return settings.RuntimeSettings{}, domain.ErrNotFound
	}

	return *s.value, nil
}

func (s *memoryStore) Save(context.Context, settings.RuntimeSettings) (settings.RuntimeSettings, error) {
	return settings.RuntimeSettings{}, errors.New("the setup must not overwrite settings")
}

func (s *memoryStore) Install(
	ctx context.Context,
	value settings.RuntimeSettings,
	createOwner func(context.Context) error,
) error {
	if s.value != nil {
		return ErrClosed
	}

	if err := createOwner(ctx); err != nil {
		return err
	}

	value.Version = 1
	s.value = &value

	return nil
}

type noRuntime struct{}

func (noRuntime) Build(context.Context, settings.State) (any, error) { return struct{}{}, nil }

type memoryAudit struct{ actions []string }

func (a *memoryAudit) Create(_ context.Context, event securityaudit.Event) error {
	a.actions = append(a.actions, event.Action+":"+event.Outcome)

	return nil
}

func (a *memoryAudit) List(context.Context, string, securityaudit.Filter) ([]securityaudit.Event, error) {
	return nil, nil
}

// memoryContent records what the setup asked to install.
type memoryContent struct {
	installed []string
	options   starter.Options
	err       error
}

func (c *memoryContent) Install(
	ctx context.Context,
	owner string,
	options starter.Options,
) (starter.Result, error) {
	if err := ctx.Err(); err != nil {
		return starter.Result{}, err
	}

	c.installed, c.options = append(c.installed, owner), options

	return starter.Result{}, c.err
}

type fixture struct {
	service  *Service
	store    *memoryStore
	accounts *account.Service
	audit    *memoryAudit
	content  *memoryContent
	logs     *observer.ObservedLogs
}

func newFixture(t *testing.T, environment string) fixture {
	t.Helper()

	store, audit, content := &memoryStore{}, &memoryAudit{}, &memoryContent{}
	core, logs := observer.New(zapcore.DebugLevel)
	configuration := settings.NewService(store, domain.UTCClock{})

	controller := settings.NewController(configuration, noRuntime{}, zap.NewNop(), environment)
	if err := controller.Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}

	accounts, err := account.NewService(accounttest.NewRepository(), domain.UTCClock{})
	if err != nil {
		t.Fatal(err)
	}

	return fixture{
		service: NewService(
			store, accounts, configuration, controller, content, securityaudit.NewService(audit), zap.New(core),
			Options{Environment: environment, SettingsKeyFile: "/data/keys/settings.key"},
		),
		store: store, accounts: accounts, audit: audit, content: content, logs: logs,
	}
}

// loggedCode reads the code where the operator finds it.
func (f fixture) loggedCode(t *testing.T) string {
	t.Helper()

	entries := f.logs.FilterMessageSnippet("setup code").All()
	if len(entries) != 1 {
		t.Fatalf("log entries with a code = %d", len(entries))
	}

	return entries[0].Message[strings.LastIndex(entries[0].Message, " ")+1:]
}

func TestSetupInstallsOnceWithTheLoggedCode(t *testing.T) {
	f := newFixture(t, settings.EnvironmentProduction)

	request := Request{
		Email:         " Owner@Example.com ",
		Password:      testPassword,
		PublicAddress: "https://girdra.example.com/",
	}
	if err := f.service.Complete(t.Context(), request); !errors.Is(err, ErrClosed) {
		t.Fatalf("setup before the code exists: %v", err)
	}

	f.service.Open()

	code := f.loggedCode(t)
	if len(code) < 26 || !f.service.Required() {
		t.Fatalf("code length = %d, required = %v", len(code), f.service.Required())
	}

	for _, wrong := range []string{"", "AAAAAAAAAAAAAAAAAAAAAAAAAA", code[:len(code)-1], code + "A"} {
		request.Code = wrong
		if err := f.service.Complete(t.Context(), request); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("wrong code: %v", err)
		}
	}

	if f.store.value != nil {
		t.Fatal("a wrong code stored settings")
	}

	request.Code = " " + strings.ToLower(code) + "\n"
	if err := f.service.Complete(t.Context(), request); err != nil {
		t.Fatal(err)
	}

	value := f.store.value
	if value.AllowedGoogleEmail != testEmail || value.PublicOrigin() != "https://girdra.example.com" ||
		value.AppDomain != "girdra.example.com" || len(value.SessionSecret) < 32 ||
		len(value.ConnectorEncryptionSecret) < 32 || value.SessionSecret == value.ConnectorEncryptionSecret {
		t.Fatalf("settings of %q at %q are incomplete", value.AllowedGoogleEmail, value.PublicOrigin())
	}

	if value.OIDCEnabled() || value.MailEnabled() || value.ObjectStorageEnabled || value.MCPEnabled ||
		value.WebPushEnabled {
		t.Fatal("optional services must stay off")
	}

	if err := f.accounts.Authenticate(t.Context(), testEmail, testPassword); err != nil {
		t.Fatalf("owner password: %v", err)
	}

	if f.service.Required() {
		t.Fatal("the setup is still open")
	}

	if err := f.service.Complete(t.Context(), request); !errors.Is(err, ErrClosed) {
		t.Fatalf("second setup: %v", err)
	}

	// Even a new call to Open must not open an installed instance again.
	f.service.Open()

	if f.service.Required() {
		t.Fatal("an installed instance opened its setup again")
	}

	if len(f.audit.actions) != 1 || f.audit.actions[0] != "instance.setup:success" {
		t.Fatalf("audit = %v", f.audit.actions)
	}

	for _, entry := range f.logs.All() {
		if strings.Contains(entry.Message, testPassword) || strings.Contains(entry.Message, testEmail) {
			t.Fatalf("personal data in the log: %q", entry.Message)
		}
	}
}

func TestSetupKeepsTheCodeAfterARefusedValue(t *testing.T) {
	f := newFixture(t, settings.EnvironmentProduction)
	f.service.Open()

	valid := Request{
		Code: f.loggedCode(t), Email: testEmail, Password: testPassword, PublicAddress: "https://girdra.example.com",
	}

	for name, change := range map[string]func(*Request){
		"e-mail":   func(r *Request) { r.Email = "owner" },
		"password": func(r *Request) { r.Password = "short" },
		"address":  func(r *Request) { r.PublicAddress = "http://girdra.example.com" },
	} {
		request := valid
		change(&request)

		if err := f.service.Complete(t.Context(), request); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if f.store.value != nil {
		t.Fatal("refused values were stored")
	}

	if err := f.service.Complete(t.Context(), valid); err != nil {
		t.Fatal(err)
	}
}

func TestSetupStaysClosedOutsideProduction(t *testing.T) {
	f := newFixture(t, settings.EnvironmentDevelopment)
	f.service.Open()

	if f.service.Required() || f.logs.Len() != 0 {
		t.Fatal("development does not need a setup")
	}
}

func TestParsePublicAddress(t *testing.T) {
	for _, test := range []struct {
		raw       string
		allowHTTP bool
		want      string
	}{
		{"https://girdra.example.com", false, "https://girdra.example.com"},
		{" HTTPS://Girdra.Example.com:443/ ", false, "https://girdra.example.com"},
		{"https://girdra.example.com:8443", false, "https://girdra.example.com:8443"},
		{"http://localhost:8080", false, "http://localhost:8080"},
		{"http://girdra.localhost", false, "http://girdra.localhost"},
		{"http://127.0.0.1:80", false, "http://127.0.0.1"},
		{"http://192.168.1.20:8080", false, ""},
		{"http://192.168.1.20:8080", true, "http://192.168.1.20:8080"},
		{"http://girdra.lan", true, "http://girdra.lan"},
		{"girdra.example.com", true, ""},
		{"ftp://girdra.example.com", true, ""},
		{"https://", true, ""},
		{"https://user@girdra.example.com", true, ""},
		{"https://girdra.example.com/app", true, ""},
		{"https://girdra.example.com?a=1", true, ""},
		{"https://*.example.com", true, ""},
		{"https://[fd00::1]", true, ""},
		{"https://girdra.example.com:0", true, ""},
		{"https://girdra.example.com:70000", true, ""},
		{"https://t\u00e2ches.example.com", true, ""},
	} {
		got, err := ParsePublicAddress(test.raw, test.allowHTTP)

		switch {
		case test.want == "":
			if !errors.Is(err, domain.ErrInvalid) {
				t.Errorf("%q = %v, %v; want a refusal", test.raw, got, err)
			}
		case err != nil || got.String() != test.want:
			t.Errorf("%q = %v, %v; want %q", test.raw, got, err, test.want)
		}
	}
}

func TestSetupInstallsTheStarterContentForTheOwner(t *testing.T) {
	for name, failure := range map[string]error{"installed": nil, "failed": errors.New("database unavailable")} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, settings.EnvironmentProduction)
			f.content.err = failure
			f.service.Open()

			request := Request{
				Code: "WRONG", Email: " Owner@Example.com ", Password: testPassword,
				PublicAddress: "https://girdra.example.com", SampleData: true,
			}
			if err := f.service.Complete(t.Context(), request); !errors.Is(err, ErrWrongCode) ||
				len(f.content.installed) != 0 {
				t.Fatalf("wrong code: %v, installed = %v", err, f.content.installed)
			}

			request.Code = f.loggedCode(t)

			// The owner can sign in even without the starter content.
			if err := f.service.Complete(t.Context(), request); err != nil || f.service.Required() {
				t.Fatalf("setup: %v, still required = %t", err, f.service.Required())
			}

			if !slices.Equal(f.content.installed, []string{testEmail}) || !f.content.options.SampleData {
				t.Fatalf("installed for %v with %+v", f.content.installed, f.content.options)
			}

			if logged := f.logs.FilterMessage("install the starter content").Len(); (logged == 1) != (failure != nil) {
				t.Fatalf("logged failures = %d", logged)
			}
		})
	}
}
