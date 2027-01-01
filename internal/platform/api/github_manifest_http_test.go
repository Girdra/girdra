package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/github"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/settings"
)

const manifestTestSessionSecret = "a secret long enough for secure session cookies"

func manifestTestServer(
	t *testing.T,
	service *connector.Service,
	githubAPI string,
) *httptest.Server {
	t.Helper()

	return testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{
			Settings: settings.RuntimeSettings{
				AuthDisabled:  true,
				AppDomain:     "girdra.example",
				SessionSecret: manifestTestSessionSecret,
				Version:       1,
				UpdatedAt:     fixedClock{}.Now(),
			},
		},
		func(h *Handler) {
			h.connectors = service
			h.githubAPIBaseURL = githubAPI
		},
	)
}

func TestGitHubManifestStartRefusesWithoutConnectorEncryptionKey(t *testing.T) {
	repository := &webhookConnectorRepository{}
	service := connector.NewServiceWithSecretBox(
		repository,
		fixedClock{},
		connector.NewVersionedSecretBox(func() []connector.SecretKey { return nil }),
	)

	server := manifestTestServer(t, service, "")
	defer server.Close()

	response, err := http.Post(
		server.URL+"/api/v1/connectors/github/manifest",
		"application/json",
		strings.NewReader(`{}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", response.StatusCode)
	}

	var body struct {
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(body.Detail, "The encryption of connectors is not configured") {
		t.Fatalf("detail = %q, want a pointer to the encryption setting", body.Detail)
	}

	if len(repository.values) != 0 {
		t.Fatalf("a pending connector was created: %#v", repository.values)
	}
}

func TestGitHubManifestCallbackReportsEncryptionFailureAndArchivesConnector(t *testing.T) {
	repository := &webhookConnectorRepository{}
	keys := []connector.SecretKey{{Version: 1, Value: strings.Repeat("k", 32)}}
	service := connector.NewServiceWithSecretBox(
		repository,
		fixedClock{},
		connector.NewVersionedSecretBox(func() []connector.SecretKey { return keys }),
	)

	githubAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":7,"slug":"girdra-projects","client_id":"Iv1.x",` +
			`"client_secret":"s","webhook_secret":"w","pem":"pem"}`))
	}))
	defer githubAPI.Close()

	server := manifestTestServer(t, service, githubAPI.URL)
	defer server.Close()

	pending, err := service.Create(
		t.Context(),
		"development@local",
		"",
		"github",
		connector.ProviderGitHub,
		connector.ScopeUser,
		map[string]string{"manifestPending": "true"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	state, encoded, err := github.NewAppManifestState(
		manifestTestSessionSecret,
		"development@local",
		pending.ID,
		"/apps/github/connector",
		time.Now().UTC(),
	)
	if err != nil {
		t.Fatal(err)
	}

	// The key disappears between the start and GitHub's callback.
	keys = nil

	request, err := http.NewRequest(
		http.MethodGet,
		server.URL+"/api/github/app-manifest/callback?code=abc&state="+url.QueryEscape(encoded),
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	request.AddCookie(&http.Cookie{
		Name:     githubManifestStateCookie,
		Value:    state.Nonce,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	_ = response.Body.Close()

	if response.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302", response.StatusCode)
	}

	location, err := url.Parse(response.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}

	query := location.Query()
	if query.Get("github") != "manifest-error" || query.Get("githubValue") != "encryption" ||
		query.Get("githubApp") != "girdra-projects" {
		t.Fatalf("redirect = %s", location)
	}

	if repository.values[0].ArchivedAt == nil {
		t.Fatal("pending connector should be archived after a failed save")
	}
}

func TestGitHubManifestStartCreatesTheAppUnderAnOrganization(t *testing.T) {
	repository := &webhookConnectorRepository{}
	keys := []connector.SecretKey{{Version: 1, Value: strings.Repeat("k", 32)}}
	service := connector.NewServiceWithSecretBox(
		repository,
		fixedClock{},
		connector.NewVersionedSecretBox(func() []connector.SecretKey { return keys }),
	)

	server := manifestTestServer(t, service, "")
	defer server.Close()

	start := func(organization string) (int, string) {
		response, err := http.Post(
			server.URL+"/api/v1/connectors/github/manifest",
			"application/json",
			strings.NewReader(`{"organization":"`+organization+`"}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		var body struct {
			Action string `json:"action"`
		}

		_ = json.NewDecoder(response.Body).Decode(&body)

		return response.StatusCode, body.Action
	}

	status, action := start("Girdra")
	if status != http.StatusOK || !strings.Contains(action, "/organizations/Girdra/settings/apps/new?state=") {
		t.Fatalf("organization start = %d %q", status, action)
	}

	status, action = start("")
	if status != http.StatusOK || !strings.Contains(action, "/settings/apps/new?state=") ||
		strings.Contains(action, "/organizations/") {
		t.Fatalf("personal start = %d %q", status, action)
	}

	for _, invalid := range []string{"a/b", "-bad", "bad name", strings.Repeat("a", 40)} {
		if status, _ := start(invalid); status != http.StatusBadRequest {
			t.Fatalf("organization %q status = %d, want 400", invalid, status)
		}
	}
}
