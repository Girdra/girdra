package settings

import "testing"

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
		"nothing":      {RuntimeSettings{}, ""},
		"domain":       {RuntimeSettings{AppDomain: "girdra.example"}, "https://girdra.example"},
		"redirect":     {validSettings(), "https://girdra.example"},
		"MCP address":  {RuntimeSettings{AppDomain: "localhost", MCPPublicBaseURL: "http://localhost:8080"}, "http://localhost:8080"},
		"other domain": {RuntimeSettings{AppDomain: "girdra.example", MCPPublicBaseURL: "https://mcp.example"}, "https://girdra.example"},
	} {
		if got := test.value.PublicOrigin(); got != test.want {
			t.Errorf("%s: origin = %q, want %q", name, got, test.want)
		}
	}
}
