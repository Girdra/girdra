package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/account/accounttest"
	"go.girdra.dev/girdra/internal/household"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
)

func newTestAccounts(t *testing.T) *account.Service {
	t.Helper()

	accounts, err := account.NewService(accounttest.NewRepository(), fixedClock{})
	if err != nil {
		t.Fatal(err)
	}

	return accounts
}

func developmentState() settings.State {
	return settings.State{Settings: settings.RuntimeSettings{
		AuthDisabled:  true,
		SessionSecret: "a secret long enough for secure session cookies",
		AppDomain:     "girdra.example.com",
		Version:       1,
		UpdatedAt:     fixedClock{}.Now(),
	}}
}

func TestHouseholdPasswordLinkEndpoint(t *testing.T) {
	accounts := newTestAccounts(t)
	members := household.NewService(&memoryHouseholdMembers{}, nil, nil).WithPasswordLinks(accounts)

	server := testRouterWithRuntime(
		t, &memoryPurchases{}, config.Config{Environment: "development"}, developmentState(),
		func(h *Handler) {
			ConfigureHousehold(h, members)
			h.securityAudit = securityaudit.NewService(&auditRepositoryStub{})
		},
	)
	defer server.Close()

	const prefix = "https://girdra.example.com/set-password#"

	status, invited := sendJSON(t, http.MethodPost, server.URL+"/api/v1/household/members",
		`{"email":"camille@example.com","role":"member"}`)

	first, _ := invited["link"].(string)
	if status != http.StatusOK || !strings.HasPrefix(first, prefix) || invited["linkExpiresAt"] == nil {
		t.Fatalf("invite = %d %v", status, invited)
	}

	member, _ := invited["member"].(map[string]any)
	id, _ := member["id"].(string)

	status, renewed := sendJSON(t, http.MethodPost, server.URL+"/api/v1/household/members/"+id+"/password-link", "")

	second, _ := renewed["link"].(string)
	if status != http.StatusOK || !strings.HasPrefix(second, prefix) || second == first {
		t.Fatalf("renew = %d %v", status, renewed)
	}

	status, _ = sendJSON(t, http.MethodPost, server.URL+"/api/v1/household/members/unknown/password-link", "")
	if status != http.StatusNotFound {
		t.Fatalf("unknown member = %d", status)
	}
}

func TestSignInSettingsKeepAWayIn(t *testing.T) {
	accounts := newTestAccounts(t)
	ctx := t.Context()

	if err := accounts.Create(ctx, "with-password@example.com", "a long enough password"); err != nil {
		t.Fatal(err)
	}

	var checked []string

	handler := &Handler{}
	ConfigureSignIn(handler, accounts, func(_ context.Context, issuer string) error {
		checked = append(checked, issuer)
		if issuer == "https://down.example" {
			return errors.New("unreachable")
		}

		return nil
	})

	local := func(owner string) settings.RuntimeSettings {
		return settings.RuntimeSettings{AllowedGoogleEmail: owner}
	}
	provider := func(owner, issuer string) settings.RuntimeSettings {
		value := local(owner)
		value.GoogleClientID, value.OIDCIssuer = "client", issuer

		return value
	}

	for name, test := range map[string]struct {
		current, next settings.RuntimeSettings
		valid         bool
		checked       string
	}{
		"unchanged provider":       {provider("a@example.com", ""), provider("a@example.com", ""), true, ""},
		"new issuer":               {provider("a@example.com", ""), provider("a@example.com", "https://id.example"), true, "https://id.example"},
		"first provider":           {local("a@example.com"), provider("a@example.com", ""), true, "https://accounts.google.com"},
		"unreachable issuer":       {provider("a@example.com", ""), provider("a@example.com", "https://down.example"), false, "https://down.example"},
		"no provider, no password": {provider("a@example.com", ""), local("a@example.com"), false, ""},
		"no provider, password":    {provider("with-password@example.com", ""), local("with-password@example.com"), true, ""},
		"new owner, no password":   {local("with-password@example.com"), local("a@example.com"), false, ""},
		"unrelated change":         {local("a@example.com"), local("A@example.com"), true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			checked = nil

			if err := handler.checkSignInSettings(ctx, test.current, test.next); (err == nil) != test.valid {
				t.Fatalf("error = %v", err)
			}

			if strings.Join(checked, ",") != test.checked {
				t.Fatalf("checked = %v", checked)
			}
		})
	}
}

func TestRuntimeSettingsStoreAnotherIssuerAndTurnItOff(t *testing.T) {
	state := developmentState()

	server := testRouterWithRuntime(
		t, &memoryPurchases{}, config.Config{Environment: "development"}, state,
		func(h *Handler) { ConfigureSignIn(h, newTestAccounts(t), nil) },
	)
	defer server.Close()

	endpoint := server.URL + "/api/v1/settings/runtime"

	update := func(change map[string]any) map[string]any {
		t.Helper()

		body := map[string]any{
			"oidcIssuer": "", "googleClientId": "", "googleRedirectUrl": "",
			"googleClientSecret": map[string]string{"mode": "keep"},
			"sessionSecret":      map[string]string{"mode": "keep"},
			"allowedGoogleEmail": "owner@example.com", "appDomain": "girdra.example.com",
			"authDisabled": true, "mcpEnabled": false, "mcpPublicBaseUrl": "", "mcpAllowedOrigins": []string{},
		}
		_, current := sendJSON(t, http.MethodGet, endpoint, "")
		body["version"] = current["version"]

		for key, value := range change {
			body[key] = value
		}

		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}

		request, err := http.NewRequestWithContext(t.Context(), http.MethodPut, endpoint, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}

		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "https://girdra.example.com")

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()

		var answer map[string]any
		if err = json.NewDecoder(response.Body).Decode(&answer); err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("update = %d %v, %v", response.StatusCode, answer, err)
		}

		return answer
	}

	answer := update(map[string]any{
		"oidcIssuer": "https://id.example", "googleClientId": "client",
		"googleRedirectUrl":  "https://girdra.example.com/api/auth/callback",
		"googleClientSecret": map[string]string{"mode": "replace", "value": "secret"},
	})
	if answer["oidcIssuer"] != "https://id.example" || answer["googleClientSecretConfigured"] != true {
		t.Fatalf("settings = %v", answer)
	}

	if answer = update(nil); answer["oidcIssuer"] != "" || answer["googleClientSecretConfigured"] != false {
		t.Fatalf("settings = %v", answer)
	}
}
