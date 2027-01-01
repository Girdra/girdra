package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.girdra.dev/girdra/internal/connector"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/settings"
)

func TestGitHubConnectorOptionsRestrictConfigurationToInstallationRepositories(t *testing.T) {
	repository := &webhookConnectorRepository{}

	value, err := connector.New(
		"development@local",
		"",
		connector.ProviderGitHub,
		connector.ProviderGitHub,
		connector.ScopeUser,
		map[string]string{
			"appId":       "1",
			"clientId":    "client",
			"callbackUrl": "https://girdra.example/api/github/callback",
		},
		map[string]string{
			"accessToken": "token",
		},
		fixedClock{}.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}

	repository.values = append(repository.values, value)

	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/installations":
			if r.URL.Query().Get("per_page") != "100" || r.URL.Query().Get("page") != "1" {
				t.Fatalf("installations query = %s", r.URL.RawQuery)
			}

			_ = json.NewEncoder(w).Encode(map[string]any{
				"installations": []map[string]any{
					{"id": 42, "account": map[string]string{"login": "Acme"}},
					{"id": 43, "account": map[string]string{"login": "other"}},
				},
			})
		case "/user/installations/42/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repositories": []map[string]any{
					{"id": 1, "node_id": "R_1", "full_name": "Acme/girdra", "private": true},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer gitHub.Close()

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{
			Settings: settings.RuntimeSettings{
				AuthDisabled:  true,
				SessionSecret: "a secret long enough for secure session cookies",
				Version:       1,
				UpdatedAt:     fixedClock{}.Now(),
			},
		},
		func(h *Handler) {
			h.connectors = connector.NewService(repository, fixedClock{})
			h.githubAPIBaseURL = gitHub.URL
		},
	)
	defer server.Close()

	installations, err := http.Get(server.URL + "/api/v1/connectors/" + value.ID + "/github/installations")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = installations.Body.Close() }()

	if installations.StatusCode != http.StatusOK {
		t.Fatalf("installations status = %d", installations.StatusCode)
	}

	var installationValues []githubConnectorInstallationDTO
	if err := json.NewDecoder(installations.Body).Decode(&installationValues); err != nil {
		t.Fatal(err)
	}

	if len(installationValues) != 2 || installationValues[0].ID != 42 {
		t.Fatalf("installations = %#v", installationValues)
	}

	body, err := json.Marshal(map[string]any{
		"version":        value.Version,
		"installationId": 42,
		"repositories":   []string{"Acme/girdra"},
	})
	if err != nil {
		t.Fatal(err)
	}

	request, err := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/connectors/"+value.ID+"/github/configure",
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("configure status = %d", response.StatusCode)
	}

	if repository.values[0].Status != connector.StatusActive ||
		repository.values[0].Config["installationId"] != "42" ||
		repository.values[0].Config["repositories"] != "Acme/girdra" {
		t.Fatalf("configured connector = %#v", repository.values[0])
	}

	invalidBody, err := json.Marshal(map[string]any{
		"version":        repository.values[0].Version,
		"installationId": 42,
		"repositories":   []string{"other/not-authorized"},
	})
	if err != nil {
		t.Fatal(err)
	}

	invalidRequest, err := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/connectors/"+value.ID+"/github/configure",
		bytes.NewReader(invalidBody),
	)
	if err != nil {
		t.Fatal(err)
	}

	invalidRequest.Header.Set("Content-Type", "application/json")

	invalidResponse, err := http.DefaultClient.Do(invalidRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = invalidResponse.Body.Close() }()

	if invalidResponse.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("invalid repository status = %d", invalidResponse.StatusCode)
	}
}

func TestCreateUserGitHubConnectorDoesNotRequireWorkspace(t *testing.T) {
	repository := &webhookConnectorRepository{}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{
			Settings: settings.RuntimeSettings{
				AuthDisabled:  true,
				SessionSecret: "a secret long enough for secure session cookies",
				Version:       1,
				UpdatedAt:     fixedClock{}.Now(),
			},
		},
		func(h *Handler) {
			h.connectors = connector.NewService(repository, fixedClock{})
		},
	)
	defer server.Close()

	body := bytes.NewBufferString(`{
		"type":"github",
		"provider":"github",
		"scope":"user",
		"config":{
			"appId":"5711649",
			"clientId":"client",
			"callbackUrl":"http://localhost/api/github/callback"
		},
		"secrets":{
			"clientSecret":"client-secret",
			"webhookSecret":"webhook-secret"
		}
	}`)

	request, err := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/connectors",
		body,
	)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode == http.StatusUnprocessableEntity {
		t.Fatalf("user connector unexpectedly rejected: status=%d", response.StatusCode)
	}

	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		t.Fatalf("user connector status = %d", response.StatusCode)
	}
}

func TestGitHubRepositoryListMappingCreatesAndLinksAGirdraList(t *testing.T) {
	connectors := &webhookConnectorRepository{}

	value, err := connector.New(
		"development@local",
		"",
		connector.ProviderGitHub,
		connector.ProviderGitHub,
		connector.ScopeUser,
		map[string]string{
			"appId":          "1",
			"clientId":       "client",
			"callbackUrl":    "http://localhost/api/sso/callback",
			"installationId": "42",
			"repositories":   "Acme/girdra",
		},
		map[string]string{"accessToken": "token"},
		fixedClock{}.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}

	value.Status = connector.StatusActive
	connectors.values = append(connectors.values, value)

	organization := &organizationHTTPRepo{
		lists:   map[string]productivity.OrganizationList{},
		items:   map[string]productivity.Item{},
		fields:  map[string]productivity.FieldDefinition{},
		spaces:  map[string]productivity.Space{},
		folders: map[string]productivity.Folder{},
	}

	server := testRouterWithRuntime(
		t,
		&memoryPurchases{},
		config.Config{Environment: "development"},
		settings.State{
			Settings: settings.RuntimeSettings{
				AuthDisabled:  true,
				SessionSecret: "a secret long enough for secure session cookies",
				Version:       1,
				UpdatedAt:     fixedClock{}.Now(),
			},
		},
		func(h *Handler) {
			h.connectors = connector.NewService(connectors, fixedClock{})
			h.organization = productivity.NewOrganizationService(organization, fixedClock{})
		},
	)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/v1/connectors/" + value.ID + "/github/list-mappings")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("mapping status = %d", response.StatusCode)
	}

	var mappings struct {
		Version  uint64                 `json:"version"`
		Mappings []githubListMappingDTO `json:"mappings"`
		Lists    []githubListChoiceDTO  `json:"lists"`
	}
	if err := json.NewDecoder(response.Body).Decode(&mappings); err != nil {
		t.Fatal(err)
	}

	if mappings.Version != 1 || len(mappings.Mappings) != 1 ||
		mappings.Mappings[0].Repository != "acme/girdra" {
		t.Fatalf("mapping response = %#v", mappings)
	}

	body := bytes.NewBufferString(`{"version":1,"repository":"Acme/girdra","name":"Girdra development"}`)

	request, err := http.NewRequest(
		http.MethodPost,
		server.URL+"/api/v1/connectors/"+value.ID+"/github/list-mappings/lists",
		body,
	)
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")

	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("create mapped list status = %d", response.StatusCode)
	}

	var created struct {
		List organizationListBody `json:"list"`
	}
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	if created.List.SpaceID == "" {
		t.Fatal("personal GitHub list was created without an owning Girdra space")
	}

	if len(organization.lists) != 1 {
		t.Fatalf("created lists = %d, want 1", len(organization.lists))
	}
}

func TestGitHubConnectorServesRepositoriesOfSeveralInstallations(t *testing.T) {
	repository := &webhookConnectorRepository{}

	value, err := connector.New(
		"development@local",
		"",
		connector.ProviderGitHub,
		connector.ProviderGitHub,
		connector.ScopeUser,
		map[string]string{
			"appId":       "1",
			"clientId":    "client",
			"callbackUrl": "https://girdra.example/api/github/callback",
		},
		map[string]string{"accessToken": "token"},
		fixedClock{}.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}

	repository.values = append(repository.values, value)

	gitHub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"installations": []map[string]any{
					{"id": 42, "account": map[string]string{"login": "Acme"}},
					{"id": 43, "account": map[string]string{"login": "Girdra"}},
				},
			})
		case "/user/installations/42/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repositories": []map[string]any{{"id": 1, "node_id": "R_1", "full_name": "Acme/tools"}},
			})
		case "/user/installations/43/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repositories": []map[string]any{{"id": 2, "node_id": "R_2", "full_name": "Girdra/girdra"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer gitHub.Close()

	server := testRouterWithRuntime(
		t, &memoryPurchases{}, config.Config{Environment: "development"},
		settings.State{Settings: settings.RuntimeSettings{
			AuthDisabled: true, SessionSecret: "a secret long enough for secure session cookies",
			Version: 1, UpdatedAt: fixedClock{}.Now(),
		}},
		func(h *Handler) {
			h.connectors = connector.NewService(repository, fixedClock{})
			h.githubAPIBaseURL = gitHub.URL
		},
	)
	defer server.Close()

	configure := func(body map[string]any) int {
		t.Helper()

		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}

		request, err := http.NewRequest(
			http.MethodPost, server.URL+"/api/v1/connectors/"+value.ID+"/github/configure", bytes.NewReader(encoded),
		)
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		return response.StatusCode
	}

	status := configure(map[string]any{
		"version": value.Version,
		"installations": []map[string]any{
			{"installationId": 42, "repositories": []string{"Acme/tools"}},
			{"installationId": 43, "repositories": []string{"Girdra/girdra"}},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("configure status = %d", status)
	}

	stored := repository.values[0]
	if stored.Config["repositories"] != "Acme/tools,Girdra/girdra" || stored.Config["installationId"] != "42" ||
		stored.Config["installation_42"] != "1" || stored.Config["installation_43"] != "1" {
		t.Fatalf("configured connector = %#v", stored.Config)
	}

	for repositoryName, want := range map[string]int64{"Girdra/girdra": 43, "acme/tools": 42} {
		got, err := githubRepositoryInstallationID(stored, repositoryName)
		if err != nil || got != want {
			t.Fatalf("installation of %s = %d, %v; want %d", repositoryName, got, err, want)
		}
	}

	// A later choice of one installation clears the flag of the other.
	status = configure(map[string]any{
		"version": stored.Version,
		"installations": []map[string]any{
			{"installationId": 43, "repositories": []string{"Girdra/girdra"}},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("second configure status = %d", status)
	}

	stored = repository.values[0]
	if stored.Config["installationId"] != "43" || stored.Config["installation_42"] == "1" ||
		stored.Config["installation_43"] != "1" || stored.Config["repositories"] != "Girdra/girdra" {
		t.Fatalf("reconfigured connector = %#v", stored.Config)
	}
}
