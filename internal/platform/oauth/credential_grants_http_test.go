package oauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NyeKo-ItL/jwt"
	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/credentialgrant"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

type memoryCredentialGrantRequests struct {
	requests map[string]credentialgrant.Request
}

func newMemoryCredentialGrantRequests() *memoryCredentialGrantRequests {
	return &memoryCredentialGrantRequests{requests: map[string]credentialgrant.Request{}}
}

func (r *memoryCredentialGrantRequests) CreateRequest(_ context.Context, value credentialgrant.Request) error {
	r.requests[value.ID] = value

	return nil
}

func (r *memoryCredentialGrantRequests) GetRequest(_ context.Context, id string) (credentialgrant.Request, error) {
	value, ok := r.requests[id]
	if !ok {
		return credentialgrant.Request{}, credentialgrant.ErrNotFound
	}

	return value, nil
}

func (r *memoryCredentialGrantRequests) ApproveRequest(
	_ context.Context, id, codeHash string, now time.Time,
) (credentialgrant.Request, error) {
	value, ok := r.requests[id]
	if !ok || value.ApprovedAt != nil || value.DeniedAt != nil ||
		!value.ExpiresAt.After(now) {
		return credentialgrant.Request{}, credentialgrant.ErrConflict
	}

	value.ApprovalCodeHash = codeHash
	value.ApprovedAt = &now
	r.requests[id] = value

	return value, nil
}

func (r *memoryCredentialGrantRequests) DenyRequest(_ context.Context, id string, now time.Time) error {
	value, ok := r.requests[id]
	if !ok || value.ApprovedAt != nil || value.DeniedAt != nil {
		return credentialgrant.ErrConflict
	}

	value.DeniedAt = &now
	r.requests[id] = value

	return nil
}

func (r *memoryCredentialGrantRequests) ConsumeApproval(
	_ context.Context, codeHash string, now time.Time,
) (credentialgrant.Request, error) {
	for id, value := range r.requests {
		if value.ApprovalCodeHash != codeHash || value.ApprovedAt == nil ||
			value.ApprovalConsumedAt != nil || value.DeniedAt != nil ||
			!value.ExpiresAt.After(now) {
			continue
		}

		value.ApprovalConsumedAt = &now
		r.requests[id] = value

		return value, nil
	}

	return credentialgrant.Request{}, credentialgrant.ErrConflict
}

func TestCredentialGrantRequestRequiresSSOAndGirdraConsent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	now := time.Now().UTC().Truncate(time.Second)

	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	client := oidcclient.Client{
		ID: "app:chores", Key: "chores", Name: "Chores",
		RedirectURIs:     []string{"https://chores.example/callback"},
		ApplicationRoles: []string{"member"},
		RoleMappings:     map[string]string{"member": "member"},
		CredentialGrantPolicy: oidcclient.CredentialGrantPolicy{
			MaxTTLSeconds: 3600, AllowedRPIDs: []string{"chores.example"},
			AllowedClaims:  []string{"apps", "roles"},
			AllowedScopes:  []string{"apps", "openid"},
			AllowedActions: []string{"credential.bind"},
		},
		Version: 4,
	}
	registry := oidcApplicationAccessRegistry{client: client}
	identity := oidcprovider.Identity{
		Subject: "member-01", Email: "member@example.test", Role: actor.RoleMember,
		Apps: []string{"chores"},
	}
	providerRepository := newOIDCHTTPRepository()
	providerRepository.sessions["oidc-session-1"] = oidcprovider.Session{
		ID: "oidc-session-1", ClientKey: "chores", Subject: identity.Subject,
		Email: identity.Email, Scopes: []string{oidcprovider.ScopeOpenID, oidcprovider.ScopeApps},
		CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	keys := oidcprovider.NewSigningKeyManager(oidcHTTPKeys{
		key: oidcprovider.SigningKey{ID: "kid-1", Private: private},
	}).WithClock(func() time.Time { return now })
	provider := oidcprovider.NewService(
		providerRepository, registry, oidcHTTPIdentities{identity: identity}, keys,
	).WithClock(func() time.Time { return now }).WithIssuer(func() string { return "https://girdra.example" })

	access, err := keys.Sign(context.Background(), oidcprovider.Claims{
		Issuer: "https://girdra.example", Subject: identity.Subject, Audience: client.Key,
		ExpiresAt: now.Add(15 * time.Minute).Unix(), IssuedAt: now.Unix(),
		TokenID: "access-jti", SessionID: "oidc-session-1",
		Scope: "openid apps", TokenUse: oidcprovider.AccessTokenUse,
		Apps: []string{client.Key}, Roles: []string{"member"},
	})
	if err != nil {
		t.Fatal(err)
	}

	requests := newMemoryCredentialGrantRequests()
	audit := &oauthAuditRepository{}
	runtime := oidcConsentTestRuntime(t)
	handler := &Handler{
		applications:     oidcclient.NewService(registry),
		oidcProvider:     provider,
		credentialGrants: requests,
		runtime:          runtime,
		sessions:         auth.NewManager(runtime),
		securityAudit:    securityaudit.NewService(audit),
	}
	person := actor.Actor{
		Email: identity.Email, MemberID: identity.Subject, Role: actor.RoleMember, Apps: identity.Apps,
	}
	thumbprint := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	requestBody := `{"requestedClaims":["roles","apps"],"requestedScopes":["openid","apps"],"requestedActions":["credential.bind"],"requestedTtlSeconds":7200,"credentialId":"Y3JlZGVudGlhbC1pZC1iYXNlNjQ","credentialThumbprint":"` + thumbprint + `","rpId":"chores.example","redirectUri":"https://chores.example/callback","state":"state-value-with-enough-entropy"}`
	assertCredentialGrantRequestDenials(
		t, handler, requests, providerRepository, keys, client, identity, now, access, requestBody,
	)

	recorder := createCredentialGrantRequestResponse(t, handler, access, requestBody)

	if recorder.Code != http.StatusCreated || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("create request response %d: %s", recorder.Code, recorder.Body.String())
	}

	var response struct {
		RequestID    string `json:"requestId"`
		ConsentURL   string `json:"consentUrl"`
		EffectiveTTL int64  `json:"effectiveLifetimeSeconds"`
	}
	if err = json.Unmarshal(recorder.Body.Bytes(), &response); err != nil ||
		response.RequestID == "" || response.EffectiveTTL != 3600 ||
		!strings.Contains(response.ConsentURL, response.RequestID) {
		t.Fatalf("create request body = %s, error %v", recorder.Body.String(), err)
	}

	pending := requests.requests[response.RequestID]
	if pending.Subject != identity.Subject || pending.ClientKey != client.Key ||
		pending.AllowedTTLSeconds > client.CredentialGrantPolicy.MaxTTLSeconds ||
		pending.CredentialID != "Y3JlZGVudGlhbC1pZC1iYXNlNjQ" ||
		pending.CredentialThumbprint != thumbprint || pending.RPID != "chores.example" ||
		!slices.Equal(pending.RequestedActions, []string{"credential.bind"}) ||
		!slices.Equal(pending.RequestedScopes, []string{"apps", "openid"}) {
		t.Fatalf("request security binding = %+v", pending)
	}

	consentGet := httptest.NewRequest(http.MethodGet,
		"/oauth/oidc/credential-grants/consent/"+response.RequestID, nil)
	consentGet = consentGet.WithContext(actor.With(consentGet.Context(), person))
	consentRecorder := httptest.NewRecorder()
	getContext, _ := gin.CreateTestContext(consentRecorder)
	getContext.Request = consentGet
	getContext.Params = gin.Params{{Key: "requestId", Value: response.RequestID}}
	getContext.Set("oidc_issuer", "https://girdra.example")
	handler.credentialGrantConsentGET(getContext)

	csrfMatch := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(consentRecorder.Body.String())
	if consentRecorder.Code != http.StatusOK || len(csrfMatch) != 2 ||
		!strings.Contains(consentRecorder.Body.String(), "Chores") {
		t.Fatalf("consent page status %d: %s", consentRecorder.Code, consentRecorder.Body.String())
	}

	var csrfCookie *http.Cookie

	for _, cookie := range consentRecorder.Result().Cookies() {
		if strings.Contains(cookie.Name, "consent") {
			csrfCookie = cookie
		}
	}

	if csrfCookie == nil {
		t.Fatalf("consent CSRF cookie missing: %v", consentRecorder.Result().Cookies())
	}

	form := url.Values{"csrf": {csrfMatch[1]}, "decision": {"allow"}}
	consentPost := httptest.NewRequest(http.MethodPost,
		"/oauth/oidc/credential-grants/consent/"+response.RequestID,
		strings.NewReader(form.Encode()))
	consentPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	consentPost.AddCookie(csrfCookie)
	consentPost = consentPost.WithContext(actor.With(consentPost.Context(), person))
	postRecorder := httptest.NewRecorder()
	postContext, _ := gin.CreateTestContext(postRecorder)
	postContext.Request = consentPost
	postContext.Params = gin.Params{{Key: "requestId", Value: response.RequestID}}
	postContext.Set("oidc_issuer", "https://girdra.example")
	handler.credentialGrantConsentPOST(postContext)
	postContext.Writer.WriteHeaderNow()

	if postRecorder.Code != http.StatusFound {
		t.Fatalf("consent approval response %d: %s", postRecorder.Code, postRecorder.Body.String())
	}

	location, err := url.Parse(postRecorder.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}

	grantFragment, err := url.ParseQuery(location.Fragment)
	if err != nil {
		t.Fatal(err)
	}

	grantToken := grantFragment.Get("credential_grant")
	if grantToken == "" || grantFragment.Get("state") != pending.State ||
		location.Query().Get("credential_grant") != "" {
		t.Fatalf("approval redirect = %s", location.String())
	}

	approved := requests.requests[response.RequestID]
	if approved.ApprovalCodeHash == "" || approved.ApprovedAt == nil ||
		approved.ApprovalConsumedAt == nil {
		t.Fatal("one-time consent challenge was not consumed before grant issue")
	}

	var grantClaims oidcprovider.CredentialGrantClaims

	publicKey, ok := private.Public().(ed25519.PublicKey)
	if !ok {
		t.Fatal("generated Ed25519 key returned an unexpected public key type")
	}

	signingKey := jwt.FromEd25519PublicKey(publicKey, "kid-1")
	if err = jwt.Parse(context.Background(), grantToken, &grantClaims,
		jwt.StaticKeyProvider(signingKey),
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm),
		jwt.WithIssuer("https://girdra.example"), jwt.WithAudience(client.Key),
		jwt.WithRequiredClaims("iss", "aud", "sub", "exp", "iat", "jti"),
		jwt.WithClock(func() time.Time { return now }),
	); err != nil {
		t.Fatalf("signed grant verification: %v", err)
	}

	if grantClaims.Subject != identity.Subject || grantClaims.CredentialID != pending.CredentialID ||
		grantClaims.CredentialThumbprint != thumbprint || grantClaims.RPID != pending.RPID ||
		grantClaims.PolicyVersion != client.Version || grantClaims.RevocationVersion != 0 ||
		grantClaims.ExpiresAt-grantClaims.IssuedAt != 3600 ||
		!slices.Equal(grantClaims.Actions, []string{"credential.bind"}) {
		t.Fatalf("credential grant claims = %+v", grantClaims)
	}

	replay := httptest.NewRequest(http.MethodGet,
		"/oauth/oidc/credential-grants/consent/"+response.RequestID, nil)
	replay = replay.WithContext(actor.With(replay.Context(), person))
	replayRecorder := httptest.NewRecorder()
	replayContext, _ := gin.CreateTestContext(replayRecorder)
	replayContext.Request = replay
	replayContext.Params = gin.Params{{Key: "requestId", Value: response.RequestID}}
	handler.credentialGrantConsentGET(replayContext)

	if replayRecorder.Code != http.StatusBadRequest {
		t.Fatalf("replayed consent request response %d: %s", replayRecorder.Code, replayRecorder.Body.String())
	}

	replayPost := httptest.NewRequest(http.MethodPost,
		"/oauth/oidc/credential-grants/consent/"+response.RequestID,
		strings.NewReader(form.Encode()))
	replayPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	replayPost.AddCookie(csrfCookie)
	replayPost = replayPost.WithContext(actor.With(replayPost.Context(), person))
	replayPostRecorder := httptest.NewRecorder()
	replayPostContext, _ := gin.CreateTestContext(replayPostRecorder)
	replayPostContext.Request = replayPost
	replayPostContext.Params = gin.Params{{Key: "requestId", Value: response.RequestID}}
	replayPostContext.Set("oidc_issuer", "https://girdra.example")
	handler.credentialGrantConsentPOST(replayPostContext)
	replayPostContext.Writer.WriteHeaderNow()

	if replayPostRecorder.Code != http.StatusBadRequest {
		t.Fatalf("replayed consent POST response %d: %s",
			replayPostRecorder.Code, replayPostRecorder.Body.String())
	}
}

func assertCredentialGrantRequestDenials(
	t *testing.T,
	handler *Handler,
	requests *memoryCredentialGrantRequests,
	repository *oidcHTTPRepository,
	keys *oidcprovider.SigningKeyManager,
	client oidcclient.Client,
	identity oidcprovider.Identity,
	now time.Time,
	access, requestBody string,
) {
	t.Helper()

	if response := createCredentialGrantRequestResponse(
		t,
		handler,
		"malformed",
		requestBody,
	); response.Code != http.StatusUnauthorized {
		t.Errorf("malformed access token status=%d body=%s", response.Code, response.Body.String())
	}

	expired, err := keys.Sign(context.Background(), oidcprovider.Claims{
		Issuer: "https://girdra.example", Subject: identity.Subject, Audience: client.Key,
		ExpiresAt: now.Add(-time.Second).Unix(), IssuedAt: now.Add(-2 * time.Second).Unix(),
		TokenID: "expired-jti", SessionID: "oidc-session-1",
		Scope: "openid apps", TokenUse: oidcprovider.AccessTokenUse,
		Apps: []string{client.Key}, Roles: []string{"member"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if response := createCredentialGrantRequestResponse(
		t,
		handler,
		expired,
		requestBody,
	); response.Code != http.StatusUnauthorized {
		t.Errorf("expired access token status=%d body=%s", response.Code, response.Body.String())
	}

	wrongAudience, err := keys.Sign(context.Background(), oidcprovider.Claims{
		Issuer: "https://girdra.example", Subject: identity.Subject, Audience: "other",
		ExpiresAt: now.Add(time.Minute).Unix(), IssuedAt: now.Unix(),
		TokenID: "other-audience", SessionID: "oidc-session-1",
		Scope: "openid apps", TokenUse: oidcprovider.AccessTokenUse,
		Apps: []string{"other"}, Roles: []string{"member"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if response := createCredentialGrantRequestResponse(
		t,
		handler,
		wrongAudience,
		requestBody,
	); response.Code != http.StatusUnauthorized {
		t.Errorf("wrong audience status=%d body=%s", response.Code, response.Body.String())
	}

	repository.sessions["unknown-client-session"] = oidcprovider.Session{
		ID: "unknown-client-session", ClientKey: "unknown", Subject: identity.Subject,
		Email: identity.Email, Scopes: []string{oidcprovider.ScopeOpenID},
		CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}

	unknownClient, err := keys.Sign(context.Background(), oidcprovider.Claims{
		Issuer: "https://girdra.example", Subject: identity.Subject, Audience: "unknown",
		ExpiresAt: now.Add(time.Minute).Unix(), IssuedAt: now.Unix(),
		TokenID: "unknown-client", SessionID: "unknown-client-session",
		Scope: "openid", TokenUse: oidcprovider.AccessTokenUse,
	})
	if err != nil {
		t.Fatal(err)
	}

	if response := createCredentialGrantRequestResponse(
		t,
		handler,
		unknownClient,
		requestBody,
	); response.Code != http.StatusUnauthorized {
		t.Errorf("unknown client status=%d body=%s", response.Code, response.Body.String())
	}

	session := repository.sessions["oidc-session-1"]
	revokedAt := now
	session.RevokedAt = &revokedAt
	repository.sessions["oidc-session-1"] = session

	if response := createCredentialGrantRequestResponse(
		t,
		handler,
		access,
		requestBody,
	); response.Code != http.StatusUnauthorized {
		t.Errorf("revoked session status=%d body=%s", response.Code, response.Body.String())
	}

	session.RevokedAt = nil
	repository.sessions["oidc-session-1"] = session

	invalidClaims := strings.Replace(requestBody, `["roles","apps"]`, `["email"]`, 1)
	if response := createCredentialGrantRequestResponse(
		t,
		handler,
		access,
		invalidClaims,
	); response.Code != http.StatusBadRequest ||
		len(requests.requests) != 0 {
		t.Fatalf("unsupported claims response %d: %s", response.Code, response.Body.String())
	}

	impersonationBody := strings.Replace(
		requestBody, `"requestedClaims"`, `"targetUser":"victim","requestedClaims"`, 1,
	)
	if response := createCredentialGrantRequestResponse(
		t,
		handler,
		access,
		impersonationBody,
	); response.Code != http.StatusBadRequest ||
		len(requests.requests) != 0 {
		t.Fatalf("target-user override response %d: %s", response.Code, response.Body.String())
	}

	unallowedRPID := strings.Replace(requestBody, `"rpId":"chores.example"`, `"rpId":"other.example"`, 1)
	if response := createCredentialGrantRequestResponse(
		t,
		handler,
		access,
		unallowedRPID,
	); response.Code != http.StatusBadRequest {
		t.Errorf("unconfigured RP ID status=%d body=%s", response.Code, response.Body.String())
	}

	unallowedScope := strings.Replace(requestBody, `["openid","apps"]`, `["openid","email"]`, 1)
	if response := createCredentialGrantRequestResponse(
		t,
		handler,
		access,
		unallowedScope,
	); response.Code != http.StatusBadRequest {
		t.Errorf("scope absent from SSO access token status=%d body=%s", response.Code, response.Body.String())
	}
}

func createCredentialGrantRequestResponse(
	t *testing.T,
	handler *Handler,
	token, body string,
) *httptest.ResponseRecorder {
	t.Helper()

	response := httptest.NewRecorder()
	requestContext, _ := gin.CreateTestContext(response)
	requestContext.Request = httptest.NewRequest(http.MethodPost,
		"/oauth/oidc/credential-grants/requests", strings.NewReader(body))
	requestContext.Request.Header.Set("Authorization", "Bearer "+token)
	requestContext.Set("oidc_issuer", "https://girdra.example")
	handler.createCredentialGrantRequest(requestContext)

	return response
}

func oidcConsentTestRuntime(t *testing.T) *settings.Controller {
	t.Helper()

	controller := settings.NewController(
		settings.NewService(oidcHTTPSettingsRepository{value: settings.RuntimeSettings{
			GoogleClientID:     "client",
			GoogleClientSecret: "secret",
			GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
			AllowedGoogleEmail: "owner@example.test",
			SessionSecret:      strings.Repeat("s", 32),
			AppDomain:          "girdra.example",
			Version:            1,
		}}, oidcHTTPClock{}),
		auth.NewBuilder(config.Config{}), zap.NewNop(), settings.EnvironmentTest,
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	return controller
}
