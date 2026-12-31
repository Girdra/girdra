package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOAuthURL(t *testing.T) {
	client := Client{ClientID: "client", OAuthBaseURL: "https://github.test"}

	value, err := client.OAuthURL("state", "https://girdra.test/api/github/callback", []string{"read:user", "repo"})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(value, "client_id=client") ||
		!strings.Contains(value, "state=state") ||
		!strings.Contains(value, "scope=read%3Auser+repo") {
		t.Fatalf("OAuth URL = %q", value)
	}
}

func TestCompareCommitsReportsReachabilityStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet ||
			request.URL.Path != "/repos/owner/repo/compare/merge-sha...release-sha" {
			t.Fatalf("request = %s %s", request.Method, request.URL.Path)
		}

		_ = json.NewEncoder(writer).Encode(map[string]string{"status": "ahead"})
	}))
	defer server.Close()

	comparison, err := (Client{APIBaseURL: server.URL}).CompareCommits(
		context.Background(), "token", "owner", "repo", "merge-sha", "release-sha",
	)
	if err != nil {
		t.Fatal(err)
	}

	if comparison.Status != "ahead" {
		t.Fatalf("comparison status = %q", comparison.Status)
	}
}

func TestConvertAppManifestReturnsPEM(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app-manifests/code/conversions" {
			t.Fatalf("path = %s", r.URL.Path)
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": 42, "slug": "girdra", "client_id": "client", "client_secret": "secret",
			"webhook_secret": "hook", "pem": "-----BEGIN PRIVATE KEY-----\\nkey\\n-----END PRIVATE KEY-----\\n",
		})
	}))
	defer server.Close()

	credentials, err := (Client{APIBaseURL: server.URL}).ConvertAppManifest(context.Background(), "code")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(credentials.PrivateKey, "BEGIN PRIVATE KEY") {
		t.Fatalf("pem = %q", credentials.PrivateKey)
	}
}

func TestInstallationRepositories(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/installations/42/repositories" ||
			r.URL.Query().Get("per_page") != "100" ||
			r.URL.Query().Get("page") != "1" {
			t.Fatalf("request = %s", r.URL.String())
		}

		if r.Header.Get("Authorization") != "Bearer token" {
			t.Fatalf("authorization = %s", r.Header.Get("Authorization"))
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"repositories": []map[string]any{
				{"id": 7, "full_name": "Acme/girdra", "name": "girdra"},
			},
		})
	}))
	defer server.Close()

	values, err := (Client{APIBaseURL: server.URL}).InstallationRepositories(
		context.Background(),
		"token",
		42,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(values) != 1 || values[0].FullName != "Acme/girdra" {
		t.Fatalf("repositories = %#v", values)
	}
}

func TestRefreshTokenRotatesBothTokens(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/login/oauth/access_token" {
			t.Fatalf("path = %s", r.URL.Path)
		}

		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}

		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "old-refresh" ||
			r.Form.Get("client_id") != "client" || r.Form.Get("client_secret") != "secret" {
			t.Fatalf("form = %v", r.Form)
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "new-access", "refresh_token": "new-refresh",
			"expires_in": 28800, "refresh_token_expires_in": 15897600,
		})
	}))
	defer server.Close()

	token, err := (Client{OAuthBaseURL: server.URL, ClientID: "client", ClientSecret: "secret"}).
		RefreshToken(context.Background(), "old-refresh")
	if err != nil {
		t.Fatal(err)
	}

	if token.AccessToken != "new-access" || token.RefreshToken != "new-refresh" ||
		token.ExpiresAt.IsZero() || token.RefreshTokenExpiresAt.IsZero() {
		t.Fatalf("token = %#v", token)
	}
}

func TestListPullRequestsKeepsGitHubRefusalDetails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Accepted-GitHub-Permissions", "pull_requests=read")
		w.Header().Set("X-RateLimit-Remaining", "4999")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Resource not accessible by integration"}`))
	}))
	defer server.Close()

	_, err := (Client{APIBaseURL: server.URL}).ListPullRequests(context.Background(), "token", "acme", "ingress")

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}

	if !apiErr.MissingPermission() || apiErr.RateLimited || apiErr.AcceptedPermissions != "pull_requests=read" ||
		apiErr.Message != "Resource not accessible by integration" {
		t.Fatalf("apiErr = %#v", apiErr)
	}

	if !strings.Contains(err.Error(), "HTTP 403 Forbidden: Resource not accessible by integration") {
		t.Fatalf("message = %s", err.Error())
	}
}

func TestListPullRequestsRecognizesRateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "1795000000")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded for user ID 1."}`))
	}))
	defer server.Close()

	_, err := (Client{APIBaseURL: server.URL}).ListPullRequests(context.Background(), "token", "o", "r")

	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.RateLimited || apiErr.MissingPermission() ||
		!apiErr.RetryAt.Equal(time.Unix(1795000000, 0).UTC()) {
		t.Fatalf("err = %#v", err)
	}
}
