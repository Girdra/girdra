package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/settings"
)

func TestConnectorViewNeverReturnsManifestPEM(t *testing.T) {
	const pem = "-----BEGIN PRIVATE KEY-----secret material-----END PRIVATE KEY-----"

	dto := connectorView(connector.Connector{
		Provider: connector.ProviderGitHub,
		Config:   map[string]string{"installUrl": "https://github.test/install", "manifestVersion": "1"},
		Secrets:  map[string]string{"privateKey": pem, "clientSecret": "secret", "webhookSecret": "hook"},
	})

	body, err := json.Marshal(dto)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(body), pem) || strings.Contains(string(body), "secret material") {
		t.Fatalf("connector API DTO exposed private key: %s", body)
	}

	if dto.Config["installUrl"] == "" || dto.Config["manifestVersion"] == "" {
		t.Fatalf("manifest navigation missing from DTO config: %#v", dto.Config)
	}
}

func TestHealthAndOpenAPI(t *testing.T) {
	server := testRouter(t)
	defer server.Close()

	for _, path := range []string{"/health", "/api/openapi.json", "/api/docs"} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}

		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s: got %d", path, response.StatusCode)
		}
	}
}

func TestOpenAPIContainsGenericScopeAndOmitsRetiredDomains(t *testing.T) {
	server := testRouter(t)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	var document struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"/api/v1/lists",
		"/api/v1/items",
		"/api/v1/task-types",
		"/api/v1/settings/runtime",
		"/api/v1/options",
		"/api/v1/household/members",
		"/api/v1/item-prefixes",
		"/api/v1/connectors",
	} {
		if _, ok := document.Paths[path]; !ok {
			t.Errorf("generic route %s is missing from OpenAPI", path)
		}
	}

	for _, path := range []string{
		"/api/v1/purchases",
		"/api/v1/quotes",
		"/api/v1/budget-categories",
		"/api/v1/payments",
		"/api/v1/financial-flows",
		"/api/v1/patrimonies",
		"/api/v1/market-data/instruments",
		"/api/v1/bank-connections",
	} {
		if _, ok := document.Paths[path]; ok {
			t.Errorf("retired route %s is still registered in OpenAPI", path)
		}
	}
}

func TestOutOfScopeRoutesAreNotMounted(t *testing.T) {
	server := testRouter(t)
	defer server.Close()

	for _, path := range []string{
		"/api/v1/purchases",
		"/api/v1/quotes",
		"/api/v1/budget-categories",
		"/api/v1/payments",
		"/api/v1/financial-flows",
		"/api/v1/patrimonies",
		"/api/v1/market-data/instruments",
		"/api/v1/bank-connections",
		"/api/v1/receiver/enable-banking/aspsps",
	} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}

		_ = response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("%s returned %d, want 404", path, response.StatusCode)
		}
	}
}

func TestValidSettingsOriginAllowsExactApplicationAndLoopback(t *testing.T) {
	value := settings.RuntimeSettings{
		GoogleRedirectURL: "https://girdra.example/api/auth/callback",
		AppDomain:         "girdra.example",
	}
	for _, origin := range []string{
		"https://girdra.example",
		"http://localhost:5173",
		"http://127.0.0.1:4173",
		"http://[::1]:5173",
	} {
		if !validSettingsOrigin(origin, value) {
			t.Errorf("expected origin %q to be allowed", origin)
		}
	}

	for _, origin := range []string{
		"http://example.com",
		"https://evil.example",
		"http://localhost.evil.example:5173",
		"http://localhost:5173/path",
	} {
		if validSettingsOrigin(origin, value) {
			t.Errorf("expected origin %q to be rejected", origin)
		}
	}
}

func TestRuntimeSettingsRemainsAvailableAndRedactsSecrets(t *testing.T) {
	sessionSecret := strings.Repeat("s", 40)
	googleSecret := strings.Repeat("g", 40)
	smtpSecret := strings.Repeat("m", 40)

	server := testRouterWithRuntime(
		t,
		nil,
		config.Config{Environment: "development"},
		settings.State{
			Settings: settings.RuntimeSettings{
				AuthDisabled:       true,
				SessionSecret:      sessionSecret,
				GoogleClientSecret: googleSecret,
				SMTPPassword:       smtpSecret,
				MCPEnabled:         false,
				Version:            1,
				UpdatedAt:          fixedClock{}.Now(),
			},
		},
	)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/v1/settings/runtime")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusOK ||
		response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("settings response status=%d cache=%q body=%s",
			response.StatusCode, response.Header.Get("Cache-Control"), body)
	}

	for _, secret := range []string{
		sessionSecret,
		googleSecret,
		smtpSecret,
	} {
		if strings.Contains(string(body), secret) {
			t.Errorf("runtime settings leaked secret %q", secret)
		}
	}

	if !strings.Contains(string(body), `"googleClientSecretConfigured":true`) ||
		!strings.Contains(string(body), `"sessionSecretConfigured":true`) {
		t.Fatalf("redacted secret indicators missing from settings response: %s", body)
	}
}
