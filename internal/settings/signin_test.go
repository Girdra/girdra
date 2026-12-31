package settings

import (
	"net/url"
	"testing"
)

func localSettings() RuntimeSettings {
	value := validSettings()
	value.GoogleClientID, value.GoogleClientSecret, value.GoogleRedirectURL = "", "", ""

	return value
}

func TestValidateOIDCIsOptionalAndGeneric(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*RuntimeSettings)
		valid  bool
	}{
		{"no provider", func(*RuntimeSettings) {}, true},
		{"no owner", func(v *RuntimeSettings) { v.AllowedGoogleEmail = "" }, false},
		{"no domain", func(v *RuntimeSettings) { v.AppDomain = "" }, false},
		{"client without secret", func(v *RuntimeSettings) { v.GoogleClientID = "client" }, false},
		{"issuer alone", func(v *RuntimeSettings) { v.OIDCIssuer = "https://id.example" }, false},
		{"secret alone", func(v *RuntimeSettings) { v.GoogleClientSecret = "secret" }, false},
		{"other provider", func(v *RuntimeSettings) {
			*v = validSettings()
			v.OIDCIssuer = "https://id.example/realms/home"
		}, true},
		{"insecure issuer", func(v *RuntimeSettings) {
			*v = validSettings()
			v.OIDCIssuer = "http://id.example"
		}, false},
		{"issuer with a query", func(v *RuntimeSettings) {
			*v = validSettings()
			v.OIDCIssuer = "https://id.example?tenant=1"
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			value := localSettings()
			test.mutate(&value)

			if err := Validate(EnvironmentProduction, value); (err == nil) != test.valid {
				t.Fatalf("Validate = %v", err)
			}
		})
	}
}

func TestExistingGoogleSettingsKeepTheirIssuer(t *testing.T) {
	value := validSettings()
	if !value.OIDCEnabled() || value.EffectiveOIDCIssuer() != "https://accounts.google.com" {
		t.Fatalf("issuer = %q", value.EffectiveOIDCIssuer())
	}

	value.OIDCIssuer = "https://id.example"
	if value.EffectiveOIDCIssuer() != "https://id.example" {
		t.Fatalf("issuer = %q", value.EffectiveOIDCIssuer())
	}

	if localSettings().OIDCEnabled() {
		t.Fatal("no provider is configured")
	}
}

func TestPublicOrigin(t *testing.T) {
	for name, test := range map[string]struct {
		value RuntimeSettings
		want  string
	}{
		"nothing":     {RuntimeSettings{}, ""},
		"domain":      {RuntimeSettings{AppDomain: "girdra.example"}, "https://girdra.example"},
		"redirect":    {validSettings(), "https://girdra.example"},
		"MCP address": {RuntimeSettings{AppDomain: "localhost", MCPPublicBaseURL: "http://localhost:8080"}, "http://localhost:8080"},
		"installed over HTTP, provider added later": {
			RuntimeSettings{
				AppDomain: "girdra.lan", MCPPublicBaseURL: "http://girdra.lan:8080",
				GoogleRedirectURL: "https://girdra.lan/api/auth/callback",
			}, "http://girdra.lan:8080",
		},
		"other domain": {RuntimeSettings{AppDomain: "girdra.example", MCPPublicBaseURL: "https://mcp.example"}, "https://girdra.example"},
	} {
		if got := test.value.PublicOrigin(); got != test.want {
			t.Errorf("%s: origin = %q, want %q", name, got, test.want)
		}
	}
}

func TestAcceptsOrigin(t *testing.T) {
	secure := RuntimeSettings{AppDomain: "girdra.example", MCPPublicBaseURL: "https://girdra.example:8443"}
	local := RuntimeSettings{AppDomain: "girdra.lan", MCPPublicBaseURL: "http://girdra.lan:8080"}

	for _, test := range []struct {
		value  RuntimeSettings
		origin string
		want   bool
	}{
		{RuntimeSettings{}, "", false},
		{secure, "https://girdra.example:8443", true},
		{secure, "https://girdra.example", false},
		{secure, "http://girdra.example:8443", false},
		{local, "http://girdra.lan:8080", true},
		{local, "https://girdra.lan", true},
		{local, "http://girdra.lan", false},
		{local, "https://other.lan", false},
		{local, "null", false},
	} {
		if got := test.value.AcceptsOrigin(test.origin); got != test.want {
			t.Errorf("%q for %q = %v, want %v", test.origin, test.value.PublicOrigin(), got, test.want)
		}
	}
}

func TestWithPublicAddress(t *testing.T) {
	const redirect = "https://girdra.example/api/auth/callback"

	for name, test := range map[string]struct {
		mcp, redirect, address string
		wantMCP, wantRedirect  string
	}{
		"other host":       {"https://girdra.example", "", "https://new.example", "https://new.example", ""},
		"no MCP address":   {"", "", "https://new.example", "https://new.example", ""},
		"OIDC follows":     {"", redirect, "https://new.example:8443", "https://new.example:8443", "https://new.example:8443/api/auth/callback"},
		"OIDC stays HTTPS": {"", redirect, "http://girdra.lan:8080", "http://girdra.lan:8080", "https://girdra.lan/api/auth/callback"},
		"separate MCP":     {"https://mcp.example", redirect, "https://new.example", "https://mcp.example", "https://new.example/api/auth/callback"},
		// Nothing else stores the port.
		"separate MCP, port": {"https://mcp.example", "", "https://new.example:8443", "https://new.example:8443", ""},
	} {
		t.Run(name, func(t *testing.T) {
			address, err := url.Parse(test.address)
			if err != nil {
				t.Fatal(err)
			}

			value := RuntimeSettings{
				AppDomain: "girdra.example", MCPPublicBaseURL: test.mcp, GoogleRedirectURL: test.redirect,
			}.WithPublicAddress(address)
			if value.PublicOrigin() != test.address || value.MCPPublicBaseURL != test.wantMCP ||
				value.GoogleRedirectURL != test.wantRedirect {
				t.Fatalf(
					"address = %q, MCP = %q, OIDC = %q",
					value.PublicOrigin(),
					value.MCPPublicBaseURL,
					value.GoogleRedirectURL,
				)
			}
		})
	}
}
