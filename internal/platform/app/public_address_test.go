package app

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/config"
	platformmongo "go.girdra.dev/girdra/internal/platform/mongo"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/fx"
)

const testSecret = "a session secret long enough for the tests"

// versionedSettings compares versions as the MongoDB repository does.
type versionedSettings struct {
	value *settings.RuntimeSettings
	err   error
}

func (r *versionedSettings) Get(context.Context) (settings.RuntimeSettings, error) {
	switch {
	case r.err != nil:
		return settings.RuntimeSettings{}, r.err
	case r.value == nil:
		return settings.RuntimeSettings{}, domain.ErrNotFound
	default:
		return *r.value, nil
	}
}

func (r *versionedSettings) Save(
	_ context.Context,
	value settings.RuntimeSettings,
) (settings.RuntimeSettings, error) {
	if value.Version != r.value.Version {
		return settings.RuntimeSettings{}, domain.ErrConflict
	}

	value.Version++
	r.value = &value

	return value, nil
}

// addressUsageFunc runs between the reading and the saving of the settings.
type addressUsageFunc func() platformmongo.AddressUsage

func (f addressUsageFunc) Count(context.Context, time.Time) (platformmongo.AddressUsage, error) {
	return f(), nil
}

type addressFixture struct {
	command publicAddress
	stored  *versionedSettings
	audit   *recoveryAudit
}

func newAddressFixture(t *testing.T, address string) addressFixture {
	t.Helper()

	host, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(address, "https://"), "http://"), ":")
	stored := &versionedSettings{}
	service := settings.NewService(stored, domain.UTCClock{})

	value, err := service.Prepare(settings.EnvironmentProduction, settings.RuntimeSettings{
		AllowedGoogleEmail: "owner@example.com", SessionSecret: testSecret,
		AppDomain: host, MCPPublicBaseURL: address, SMTPHost: "smtp.example.com", Version: 3,
	})
	if err != nil {
		t.Fatal(err)
	}

	stored.value = &value
	audit := &recoveryAudit{}

	return addressFixture{
		command: newPublicAddress(
			stored,
			service,
			addressUsageFunc(func() platformmongo.AddressUsage { return platformmongo.AddressUsage{} }),
			securityaudit.NewService(audit),
			config.Config{Environment: settings.EnvironmentProduction},
		),
		stored: stored, audit: audit,
	}
}

func TestPublicAddressGraph(t *testing.T) {
	if err := fx.ValidateApp(maintenanceModule(newPublicAddress, &publicAddress{})); err != nil {
		t.Fatal(err)
	}
}

func TestPublicAddressIsShownThenCorrected(t *testing.T) {
	f := newAddressFixture(t, "https://wrong.example.com")
	before := *f.stored.value

	var out bytes.Buffer
	if err := f.command.print(t.Context(), &out); err != nil || out.String() != "https://wrong.example.com\n" {
		t.Fatalf("shown = %q, %v", out.String(), err)
	}

	out.Reset()

	if err := f.command.change(t.Context(), &out, " HTTPS://Girdra.example.com:8443/ "); err != nil {
		t.Fatal(err)
	}

	after := *f.stored.value
	if after.PublicOrigin() != "https://girdra.example.com:8443" ||
		!after.AcceptsOrigin("https://girdra.example.com:8443") {
		t.Fatalf("public address = %q", after.PublicOrigin())
	}

	want := before
	want.AppDomain, want.MCPPublicBaseURL = after.AppDomain, after.MCPPublicBaseURL

	want.Version, want.UpdatedAt = before.Version+1, after.UpdatedAt
	if !reflect.DeepEqual(after, want) {
		t.Fatal("another setting changed")
	}

	if text := out.String(); !strings.Contains(text, "No restart is needed") ||
		!strings.Contains(text, "Everyone has to sign in again") || strings.Count(text, "\n- ") != 1 ||
		strings.Contains(text, testSecret) {
		t.Fatalf("output = %q", text)
	}

	if len(f.audit.events) != 2 || f.audit.events[1].Action != "settings.update" ||
		f.audit.events[1].Outcome != "success" {
		t.Fatalf("events = %+v", f.audit.events)
	}
}

func TestUnchangedPublicAddressIsNotSaved(t *testing.T) {
	f := newAddressFixture(t, "https://girdra.example.com")

	var out bytes.Buffer
	if err := f.command.change(t.Context(), &out, "https://girdra.example.com:443/"); err != nil {
		t.Fatal(err)
	}

	if f.stored.value.Version != 3 || len(f.audit.events) != 0 || !strings.Contains(out.String(), "nothing changed") {
		t.Fatalf("version = %d, output = %q", f.stored.value.Version, out.String())
	}
}

func TestRefusedPublicAddressChangesNothing(t *testing.T) {
	for name, test := range map[string]struct {
		address   string
		allowHTTP bool
		prepare   func(*settings.RuntimeSettings)
		reason    string
	}{
		"plain HTTP":   {address: "http://192.168.1.20:8080", reason: "ALLOW_INSECURE_HTTP=true"},
		"IPv6":         {address: "https://[fd00::1]", reason: "IPv4 address"},
		"path":         {address: "https://girdra.example.com/app", reason: "without a path"},
		"empty":        {address: "", reason: "full public address"},
		"MCP on HTTP":  {"http://girdra.lan", true, enableMCP, "MCP server is on and needs HTTPS"},
		"bad settings": {"https://new.example.com", false, func(v *settings.RuntimeSettings) { v.SessionSecret = "short" }, "session secret must have at least 32 bytes"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAddressFixture(t, "https://girdra.example.com")
			f.command.config.AllowInsecureHTTP = test.allowHTTP

			if test.prepare != nil {
				test.prepare(f.stored.value)
			}

			before := *f.stored.value

			var out bytes.Buffer

			err := f.command.change(t.Context(), &out, test.address)
			if err == nil || !strings.Contains(err.Error(), "nothing changed") ||
				!strings.Contains(err.Error(), test.reason) {
				t.Fatalf("error = %v", err)
			}

			if out.Len() != 0 || !reflect.DeepEqual(*f.stored.value, before) {
				t.Fatalf("settings changed, output = %q", out.String())
			}
		})
	}
}

func TestPlainHTTPPublicAddressFollowsTheEnvironment(t *testing.T) {
	f := newAddressFixture(t, "https://girdra.example.com")
	f.command.config.AllowInsecureHTTP = true

	if err := f.command.change(t.Context(), &bytes.Buffer{}, "http://192.168.1.20:8080"); err != nil {
		t.Fatal(err)
	}

	if origin := f.stored.value.PublicOrigin(); origin != "http://192.168.1.20:8080" {
		t.Fatalf("public address = %q", origin)
	}
}

func TestPublicAddressKeepsAConcurrentChange(t *testing.T) {
	f := newAddressFixture(t, "https://girdra.example.com")
	f.command.usage = addressUsageFunc(func() platformmongo.AddressUsage {
		f.stored.value.SMTPHost = "other.example.com"
		f.stored.value.Version++

		return platformmongo.AddressUsage{}
	})

	err := f.command.change(t.Context(), &bytes.Buffer{}, "https://new.example.com")
	if err == nil || !strings.Contains(err.Error(), "run the command again") {
		t.Fatalf("error = %v", err)
	}

	if value := f.stored.value; value.SMTPHost != "other.example.com" ||
		value.PublicOrigin() != "https://girdra.example.com" || value.Version != 4 {
		t.Fatalf("the concurrent change was lost: %q, %q", value.SMTPHost, value.PublicOrigin())
	}

	if last := f.audit.events[len(f.audit.events)-1]; last.Outcome != "failure" {
		t.Fatalf("outcome = %q", last.Outcome)
	}
}

func TestPublicAddressNeedsReadableSettings(t *testing.T) {
	for reason, failure := range map[string]error{
		"not set up yet": nil,
		"does not match": errors.New("the settings key does not match this database"),
	} {
		f := newAddressFixture(t, "https://girdra.example.com")
		f.stored.value, f.stored.err = nil, failure

		for _, err := range []error{
			f.command.print(t.Context(), &bytes.Buffer{}),
			f.command.change(t.Context(), &bytes.Buffer{}, "https://new.example.com"),
		} {
			if err == nil || !strings.Contains(err.Error(), reason) {
				t.Errorf("error = %v, want %q", err, reason)
			}
		}
	}
}

func enableMCP(value *settings.RuntimeSettings) {
	value.MCPEnabled, value.MCPAllowedOrigins = true, []string{"https://girdra.example.com"}
}

func TestPublicAddressWarnsAboutWhatTheInstanceUses(t *testing.T) {
	everything := platformmongo.AddressUsage{
		Passkeys: 2, PasswordLinks: 1, Applications: 1, GitHubConnectors: 1, CalendarFeeds: 1, PushSubscriptions: 1,
	}
	enableOIDC := func(value *settings.RuntimeSettings) {
		value.GoogleClientID, value.GoogleClientSecret = "client", "provider secret"
		value.GoogleRedirectURL = "https://girdra.example.com/api/auth/callback"
	}

	for name, test := range map[string]struct {
		address string
		usage   platformmongo.AddressUsage
		prepare []func(*settings.RuntimeSettings)
		want    []string
	}{
		"nothing used": {address: "https://girdra.example.com:8443"},
		"other host": {
			"https://new.example.com", everything,
			[]func(*settings.RuntimeSettings){enableMCP, enableOIDC},
			[]string{
				"Everyone has to sign in again", "Passkeys (2) only work at the host name",
				"declare the redirect address https://new.example.com/api/auth/callback",
				"connect your assistants again, to https://new.example.com/mcp",
				"replace https://girdra.example.com with https://new.example.com in the allowed origins",
				"OIDC issuer with https://new.example.com", "GitHub connectors (1)", "links already sent (1)",
				"Calendar subscriptions (1)", "Push notifications (1)",
			},
		},
		// Passkeys, applications and GitHub only know the host name.
		"other port": {
			"https://girdra.example.com:8443", everything,
			[]func(*settings.RuntimeSettings){enableMCP, enableOIDC},
			[]string{
				"declare the redirect address https://girdra.example.com:8443/api/auth/callback",
				"connect your assistants again", "in the allowed origins", "links already sent", "Calendar subscriptions",
				"Push notifications",
			},
		},
		"plain HTTP": {
			"http://girdra.lan:8080",
			platformmongo.AddressUsage{Passkeys: 1},
			[]func(*settings.RuntimeSettings){enableOIDC},
			[]string{"Everyone has to sign in", "Passkeys (1) need HTTPS", "OIDC sign-in needs HTTPS"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newAddressFixture(t, "https://girdra.example.com")
			f.command.config.AllowInsecureHTTP = true
			f.command.usage = addressUsageFunc(func() platformmongo.AddressUsage { return test.usage })

			for _, prepare := range test.prepare {
				prepare(f.stored.value)
			}

			var out bytes.Buffer
			if err := f.command.change(t.Context(), &out, test.address); err != nil {
				t.Fatal(err)
			}

			for _, want := range test.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("missing %q", want)
				}
			}

			if count := strings.Count(out.String(), "\n- "); count != len(test.want) ||
				strings.Contains(out.String(), "secret") {
				t.Errorf("warnings = %d, want %d:\n%s", count, len(test.want), out.String())
			}
		})
	}
}
