package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
)

type passkeyHTTPRepository struct {
	credentials []PasskeyCredential
	ceremonies  []PasskeyCeremony
}

func (r *passkeyHTTPRepository) ListPasskeys(context.Context, string) ([]PasskeyCredential, error) {
	return r.credentials, nil
}

func (*passkeyHTTPRepository) FindPasskey(context.Context, []byte) (PasskeyCredential, error) {
	return PasskeyCredential{}, domain.ErrNotFound
}

func (r *passkeyHTTPRepository) CreatePasskey(_ context.Context, value PasskeyCredential) error {
	r.credentials = append(r.credentials, value)

	return nil
}

func (*passkeyHTTPRepository) RenamePasskey(context.Context, string, string, string) error {
	return nil
}

func (*passkeyHTTPRepository) DeletePasskey(context.Context, string, string) error {
	return nil
}

func (*passkeyHTTPRepository) DeleteMemberPasskeys(context.Context, string) (int64, error) {
	return 0, nil
}

func (r *passkeyHTTPRepository) StorePasskeyCeremony(_ context.Context, value PasskeyCeremony) error {
	r.ceremonies = append(r.ceremonies, value)

	return nil
}

func (*passkeyHTTPRepository) ConsumePasskeyCeremony(
	context.Context,
	string,
	string,
	string,
	time.Time,
) (PasskeyCeremony, error) {
	return PasskeyCeremony{}, domain.ErrNotFound
}

func (*passkeyHTTPRepository) UpdatePasskeyCounter(
	context.Context,
	string,
	[]byte,
	uint32,
	uint32,
	webauthn.CredentialFlags,
	time.Time,
) error {
	return nil
}

type passkeyAuditRepository struct{}

func (passkeyAuditRepository) Create(context.Context, securityaudit.Event) error { return nil }
func (passkeyAuditRepository) List(context.Context, string, securityaudit.Filter) ([]securityaudit.Event, error) {
	return nil, errors.New("not used")
}

func TestWebAuthnRPIDUsesConfiguredEnvironmentHost(t *testing.T) {
	environments := []struct {
		name   string
		host   string
		rpID   string
		origin string
	}{
		{
			name: "production",
			host: "girdra.example", rpID: "girdra.example",
			origin: "https://girdra.example",
		},
		{
			name: "preproduction",
			host: "preprod.girdra.example", rpID: "preprod.girdra.example",
			origin: "https://preprod.girdra.example",
		},
		{
			name: "nested subdomain",
			host: "girdra.example.co.uk", rpID: "girdra.example.co.uk",
			origin: "https://girdra.example.co.uk",
		},
	}

	for _, environment := range environments {
		t.Run(environment.name, func(t *testing.T) {
			provider, rpID, origin, err := webAuthnFor(environment.host, "")
			if err != nil {
				t.Fatal(err)
			}

			if rpID != environment.rpID || origin != environment.origin {
				t.Fatalf("RP ID/origin = %q/%q", rpID, origin)
			}

			if got := provider.Config.GetRPID(); got != rpID {
				t.Fatalf("configured RP ID = %q, want %q", got, rpID)
			}

			if got := provider.Config.GetOrigins(); len(got) != 1 || got[0] != origin {
				t.Fatalf("configured origins = %v, want only %q", got, origin)
			}
		})
	}
}

func TestWebAuthnRegistrationRequiresDiscoverableUserVerification(t *testing.T) {
	provider, _, _, err := webAuthnFor("girdra.example.com", "")
	if err != nil {
		t.Fatal(err)
	}

	selection := provider.Config.AuthenticatorSelection
	if selection.ResidentKey != protocol.ResidentKeyRequirementRequired ||
		selection.UserVerification != protocol.VerificationRequired {
		t.Fatalf("authenticator selection = %+v", selection)
	}
}

func TestWebAuthnLocalhostOrigin(t *testing.T) {
	_, rpID, origin, err := webAuthnFor("localhost", "")
	if err != nil {
		t.Fatal(err)
	}

	if rpID != "localhost" || origin != "http://localhost" {
		t.Fatalf("RP ID/origin = %q/%q", rpID, origin)
	}
}

func TestPasskeyNameIsTrimmedAndBoundedByCharacters(t *testing.T) {
	if !validPasskeyName("  phone key  ") {
		t.Fatal("a short non-ASCII display name should be accepted")
	}

	if validPasskeyName(" \t ") {
		t.Fatal("an empty display name should be rejected")
	}

	if validPasskeyName(strings.Repeat("x", 81)) {
		t.Fatal("a display name over 80 characters should be rejected")
	}
}

func TestStoredPasskeyReconstructsVerificationFlagsAndCounter(t *testing.T) {
	credentials := toWebAuthnCredentials([]PasskeyCredential{{
		ID: []byte("credential"), PublicKey: []byte("public"),
		Counter: 9, UserPresent: true, UserVerified: true,
		BackupEligible: true, BackupState: false,
	}})
	if len(credentials) != 1 {
		t.Fatalf("credential count = %d", len(credentials))
	}

	credential := credentials[0]
	if credential.Authenticator.SignCount != 9 ||
		!credential.Flags.UserPresent || !credential.Flags.UserVerified ||
		!credential.Flags.BackupEligible || credential.Flags.BackupState {
		t.Fatalf("stored credential fields were not restored: %+v", credential)
	}
}

func TestPublicKeyOptionsUseWebAuthnJSONShape(t *testing.T) {
	payload := publicKeyOptions(map[string]any{
		"challenge": "AQID",
		"user":      map[string]string{"id": "BAUG"},
	}, "challenge-id")

	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded["challengeId"] != "challenge-id" || decoded["challenge"] != "AQID" {
		t.Fatalf("unexpected options shape: %s", encoded)
	}
}

func TestPasskeyLoginRateLimitIsTenAttemptsPerMinuteAndRemoteAddress(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(t, settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example.com/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a sufficiently long session secret for tests",
		AppDomain:          "girdra.example.com",
	})
	newContext := func(remoteAddr string) *gin.Context {
		context, _ := gin.CreateTestContext(httptest.NewRecorder())
		context.Request = httptest.NewRequest("POST", "/api/auth/passkeys/login/options", nil)
		context.Request.RemoteAddr = remoteAddr

		return context
	}

	for attempt := range 20 {
		if !manager.allowPasskeyLogin(newContext("192.0.2.1:1234")) {
			t.Fatalf("attempt %d was unexpectedly limited", attempt+1)
		}
	}

	if manager.allowPasskeyLogin(newContext("192.0.2.1:1234")) {
		t.Fatal("21st request should be rate limited")
	}

	if !manager.allowPasskeyLogin(newContext("192.0.2.2:1234")) {
		t.Fatal("a different remote address should have a separate limit")
	}
}

func TestPasskeyHTTPRoutesListAndBeginUserBoundRegistration(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(t, settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example.com/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a sufficiently long session secret for tests",
		AppDomain:          "girdra.example.com",
	})
	repository := &passkeyHTTPRepository{}
	manager.SetPasskeyRepository(repository)
	manager.securityAudit = securityaudit.NewService(passkeyAuditRepository{})

	token, _, err := manager.accessToken("owner@example.com", "Owner", "", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	manager.Register(router)

	listRequest := httptest.NewRequest(http.MethodGet, "/api/auth/passkeys", nil)
	listRequest.Header.Set("Authorization", "Bearer "+token)

	listResponse := httptest.NewRecorder()
	router.ServeHTTP(listResponse, listRequest)

	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"credentials":[]`) {
		t.Fatalf("list passkeys: status=%d body=%s", listResponse.Code, listResponse.Body.String())
	}

	optionsRequest := httptest.NewRequest(
		http.MethodPost, "/api/auth/passkeys/registration/options", nil,
	)
	optionsRequest.Header.Set("Authorization", "Bearer "+token)
	optionsRequest.Header.Set("Origin", "https://girdra.example.com")

	optionsResponse := httptest.NewRecorder()
	router.ServeHTTP(optionsResponse, optionsRequest)

	if optionsResponse.Code != http.StatusOK {
		t.Fatalf("registration options status=%d body=%s", optionsResponse.Code, optionsResponse.Body.String())
	}

	var response struct {
		ChallengeID string `json:"challengeId"`
		Challenge   string `json:"challenge"`
		RP          struct {
			ID string `json:"id"`
		} `json:"rp"`
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(optionsResponse.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if response.ChallengeID == "" || response.Challenge == "" ||
		response.RP.ID != "girdra.example.com" || response.User.ID == "" {
		t.Fatalf("invalid registration options: %+v", response)
	}

	if len(repository.ceremonies) != 1 ||
		repository.ceremonies[0].UserEmail != "owner@example.com" ||
		repository.ceremonies[0].Purpose != passkeyRegistration ||
		time.Until(repository.ceremonies[0].ExpiresAt) > passkeyChallengeTTL {
		t.Fatalf("registration challenge was not bound to the account and expiry: %+v", repository.ceremonies)
	}

	if len(optionsResponse.Result().Cookies()) == 0 {
		t.Fatal("registration challenge cookie was not set")
	}
}

func TestPasskeyLoginOptionsBindDiscoverableChallengeToOIDCReturn(t *testing.T) {
	gin.SetMode(gin.TestMode)

	manager := testManager(t, settings.RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example.com/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "a sufficiently long session secret for tests",
		AppDomain:          "girdra.example.com",
	})
	repository := &passkeyHTTPRepository{}
	manager.SetPasskeyRepository(repository)

	router := gin.New()
	manager.Register(router)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/passkeys/login/options",
		strings.NewReader(`{"returnTo":"/oauth/oidc/authorize?client_id=chores"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://girdra.example.com")
	request.RemoteAddr = "192.0.2.10:1234"
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("login options status=%d body=%s", response.Code, response.Body.String())
	}

	var result struct {
		ChallengeID string `json:"challengeId"`
		Challenge   string `json:"challenge"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}

	if result.ChallengeID == "" || result.Challenge == "" ||
		len(repository.ceremonies) != 1 ||
		repository.ceremonies[0].Purpose != passkeyLogin ||
		repository.ceremonies[0].ReturnTo != "/oauth/oidc/authorize?client_id=chores" {
		t.Fatalf("login challenge was not bound to the OIDC return: %+v %+v", result, repository.ceremonies)
	}

	invalid := httptest.NewRequest(
		http.MethodPost, "/api/auth/passkeys/login/options",
		strings.NewReader(`{"returnTo":"https://attacker.example/"}`),
	)
	invalid.Header.Set("Content-Type", "application/json")
	invalid.Header.Set("Origin", "https://girdra.example.com")
	invalid.RemoteAddr = "192.0.2.11:1234"
	invalidResponse := httptest.NewRecorder()
	router.ServeHTTP(invalidResponse, invalid)

	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("external return URL status=%d, want 400", invalidResponse.Code)
	}
}

func TestPasskeyOriginKeepsTheConfiguredPort(t *testing.T) {
	_, rpID, origin, err := webAuthnFor("girdra.example.com", "https://girdra.example.com:8443")
	if err != nil || rpID != "girdra.example.com" || origin != "https://girdra.example.com:8443" {
		t.Fatalf("passkey config = %q, %q, %v", rpID, origin, err)
	}
}
