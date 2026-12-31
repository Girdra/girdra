package api

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGitHubAppGrantListsWhatToAddAndAccept(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	privateKey := string(
		pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}),
	)

	gitHub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.HasPrefix(request.Header.Get("Authorization"), "Bearer ey") {
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		writer.Header().Set("Content-Type", "application/json")

		switch request.URL.Path {
		case "/app":
			_, _ = writer.Write(
				[]byte(
					`{"slug":"girdra-projects","permissions":{"metadata":"read","actions":"read","checks":"read","contents":"read","issues":"write","pull_requests":"read"},"events":["pull_request","workflow_run"]}`,
				),
			)
		case "/app/installations/42":
			_, _ = writer.Write(
				[]byte(
					`{"account":{"login":"Acme","type":"User"},"permissions":{"metadata":"read","actions":"read","checks":"read","issues":"write","pull_requests":"read"},"events":["pull_request","workflow_run"]}`,
				),
			)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer gitHub.Close()

	fixture := newGitHubSyncFixture(t, gitHub, map[string]string{"appSlug": "girdra-projects"}, map[string]string{
		"privateKey": privateKey,
	})

	response, err := http.Get(fixture.server.URL + "/api/v1/connectors/" + fixture.connectorID + "/github/app-grant")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	var value githubAppGrantDTO
	if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
		t.Fatal(err)
	}

	if !value.Checkable || value.UpToDate || len(value.AppEvents) != 5 || len(value.AppPermissions) != 0 {
		t.Fatalf("grant = %+v", value)
	}

	if len(value.InstallationPermissions) != 1 || value.InstallationPermissions[0].Name != "contents" ||
		value.InstallationSettingsURL != gitHub.URL+"/settings/installations/42" ||
		value.AppSettingsURL != gitHub.URL+"/settings/apps/girdra-projects/permissions" {
		t.Fatalf("grant = %+v", value)
	}
}
