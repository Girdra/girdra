package oauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.girdra.dev/girdra/internal/securityaudit"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

type oidcHTTPRepository struct {
	mu          sync.Mutex
	codes       map[string]oidcprovider.AuthorizationCode
	sessions    map[string]oidcprovider.Session
	refresh     map[string]memoryHTTPRefreshToken
	revocations []oidcprovider.Revocation
	sequence    int64
}

type memoryHTTPRefreshToken struct {
	sessionID string
	expiresAt time.Time
	consumed  bool
	revoked   bool
}

func newOIDCHTTPRepository() *oidcHTTPRepository {
	return &oidcHTTPRepository{
		codes:    map[string]oidcprovider.AuthorizationCode{},
		sessions: map[string]oidcprovider.Session{},
		refresh:  map[string]memoryHTTPRefreshToken{},
	}
}

func (r *oidcHTTPRepository) AppendRevocation(
	_ context.Context,
	value oidcprovider.Revocation,
) (oidcprovider.Revocation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, current := range r.revocations {
		if current.IdempotencyKey == value.IdempotencyKey {
			return current, nil
		}
	}

	r.sequence++
	value.Sequence = r.sequence
	value.Version = r.sequence
	r.revocations = append(r.revocations, value)

	return value, nil
}

func (r *oidcHTTPRepository) ListRevocations(
	_ context.Context,
	clientKey, subject string,
	cursor int64,
	limit int,
) ([]oidcprovider.Revocation, int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	values := make([]oidcprovider.Revocation, 0)
	for _, value := range r.revocations {
		if value.ClientKey == clientKey && value.Subject == subject &&
			value.Sequence > cursor && len(values) < limit {
			values = append(values, value)
		}
	}

	next := cursor
	if len(values) > 0 {
		next = values[len(values)-1].Sequence
	}

	return values, next, nil
}

func (r *oidcHTTPRepository) AcknowledgeRevocation(
	_ context.Context,
	clientKey, subject, eventID string,
	at time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for index := range r.revocations {
		value := &r.revocations[index]
		if value.ClientKey == clientKey && value.Subject == subject && value.EventID == eventID {
			value.AcknowledgedAt = &at

			return nil
		}
	}

	return domain.ErrNotFound
}

func (r *oidcHTTPRepository) CreateCode(
	_ context.Context,
	value oidcprovider.AuthorizationCode,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.codes[value.Hash] = value

	return nil
}

func (r *oidcHTTPRepository) ConsumeCode(
	_ context.Context,
	hash string,
	now time.Time,
) (oidcprovider.AuthorizationCode, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.codes[hash]
	if !ok || !value.ExpiresAt.After(now) {
		return oidcprovider.AuthorizationCode{}, oidcprovider.ErrInvalidGrant
	}

	delete(r.codes, hash)

	return value, nil
}

func (r *oidcHTTPRepository) CreateSession(
	_ context.Context,
	value oidcprovider.Session,
	refreshHash string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.sessions[value.ID] = value
	if refreshHash != "" {
		r.refresh[refreshHash] = memoryHTTPRefreshToken{sessionID: value.ID, expiresAt: value.ExpiresAt}
	}

	return nil
}

func (r *oidcHTTPRepository) GetSession(_ context.Context, id string) (oidcprovider.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.sessions[id]
	if !ok {
		return oidcprovider.Session{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *oidcHTTPRepository) RotateRefresh(
	_ context.Context,
	oldHash, nextHash string,
	now time.Time,
) (oidcprovider.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	old, exists := r.refresh[oldHash]
	if !exists {
		return oidcprovider.Session{}, oidcprovider.ErrInvalidGrant
	}

	value := r.sessions[old.sessionID]
	if old.consumed {
		value.RevokedAt = &now
		r.sessions[old.sessionID] = value
		r.revokeFamilyLocked(old.sessionID)

		return oidcprovider.Session{}, oidcprovider.ErrRefreshReuse
	}

	if old.revoked || value.RevokedAt != nil || !old.expiresAt.After(now) {
		return oidcprovider.Session{}, oidcprovider.ErrInvalidGrant
	}

	old.consumed = true
	r.refresh[oldHash] = old
	value.LastUsedAt = now
	r.sessions[value.ID] = value
	r.refresh[nextHash] = memoryHTTPRefreshToken{sessionID: value.ID, expiresAt: value.ExpiresAt}

	return value, nil
}

func (r *oidcHTTPRepository) FindRefresh(
	_ context.Context,
	hash string,
) (oidcprovider.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	refresh, exists := r.refresh[hash]
	if !exists {
		return oidcprovider.Session{}, oidcprovider.ErrInvalidGrant
	}

	return r.sessions[refresh.sessionID], nil
}

func (r *oidcHTTPRepository) RevokeSession(_ context.Context, id string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.sessions[id]
	if ok && value.RevokedAt == nil {
		value.RevokedAt = &now
		r.sessions[id] = value
		r.revokeFamilyLocked(id)
	}

	return nil
}

func (r *oidcHTTPRepository) RevokeClient(_ context.Context, key string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for id, value := range r.sessions {
		if value.ClientKey == key && value.RevokedAt == nil {
			value.RevokedAt = &now
			r.sessions[id] = value
			r.revokeFamilyLocked(id)
		}
	}

	return nil
}

func (r *oidcHTTPRepository) RevokeMemberApplication(
	_ context.Context,
	email, key string,
	now time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for id, value := range r.sessions {
		if value.Email == email && value.ClientKey == key && value.RevokedAt == nil {
			value.RevokedAt = &now
			r.sessions[id] = value
			r.revokeFamilyLocked(id)
		}
	}

	return nil
}

func (r *oidcHTTPRepository) revokeFamilyLocked(id string) {
	for hash, token := range r.refresh {
		if token.sessionID == id {
			token.revoked = true
			r.refresh[hash] = token
		}
	}
}

func (r *oidcHTTPRepository) ListSessions(
	_ context.Context,
	email string,
	now time.Time,
) ([]oidcprovider.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := []oidcprovider.Session{}

	for _, value := range r.sessions {
		if value.Email == email && value.RevokedAt == nil && value.ExpiresAt.After(now) {
			result = append(result, value)
		}
	}

	return result, nil
}

func (r *oidcHTTPRepository) TouchSession(_ context.Context, id string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.sessions[id]
	if ok && value.RevokedAt == nil {
		value.LastUsedAt = now
		r.sessions[id] = value
	}

	return nil
}

type oidcHTTPApplications struct{ client oidcclient.Client }

func (r oidcHTTPApplications) Get(_ context.Context, key string) (oidcclient.Client, error) {
	if key != r.client.Key {
		return oidcclient.Client{}, oidcclient.ErrNotFound
	}

	return r.client, nil
}

func (r oidcHTTPApplications) List(context.Context) ([]oidcclient.Client, error) {
	return []oidcclient.Client{r.client}, nil
}

type oidcHTTPIdentities struct{ identity oidcprovider.Identity }

func (r oidcHTTPIdentities) ResolveOIDCIdentity(context.Context, string) (oidcprovider.Identity, error) {
	return r.identity, nil
}

type oidcHTTPKeys struct{ key oidcprovider.SigningKey }

func (r oidcHTTPKeys) Current(
	context.Context,
	time.Time,
) (oidcprovider.SigningKeyState, []oidcprovider.SigningKey, error) {
	return oidcprovider.SigningKeyState{
		CurrentID: r.key.ID, RotateAt: time.Now().Add(time.Hour),
	}, []oidcprovider.SigningKey{r.key}, nil
}

func TestOIDCTokenHTTPRequiresPKCEAndDoesNotCacheTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)

	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	client := oidcclient.Client{
		ID: "app:chores", Key: "chores", Name: "Chores",
		RedirectURIs:     []string{"https://chores.example/callback"},
		ApplicationRoles: []string{"contributor"},
		RoleMappings:     map[string]string{"member": "contributor"},
	}
	identity := oidcprovider.Identity{
		Subject: "member-01", Email: "member@example.test", Name: "Member",
		Role: actor.RoleMember, Apps: []string{"chores"},
	}
	now := time.Now().UTC()
	provider := oidcprovider.NewService(
		newOIDCHTTPRepository(),
		oidcHTTPApplications{client: client},
		oidcHTTPIdentities{identity: identity},
		oidcprovider.NewSigningKeyManager(oidcHTTPKeys{
			key: oidcprovider.SigningKey{ID: "kid-1", Private: private},
		}).WithClock(func() time.Time { return now }),
	).WithClock(func() time.Time { return now }).WithIssuer(func() string { return "https://girdra.example" })
	handler := &Handler{
		oidcProvider:  provider,
		runtime:       oidcTestRuntime(t),
		securityAudit: securityaudit.NewService(&oauthAuditRepository{}),
	}
	router := gin.New()
	router.POST("/oauth/oidc/token", handler.oidcToken)

	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])

	code, err := provider.Authorize(
		context.Background(), client.ID, client.RedirectURIs[0], challenge,
		"nonce-1",
		actor.Actor{Email: identity.Email, MemberID: identity.Subject, Role: identity.Role, Apps: identity.Apps},
		[]string{oidcprovider.ScopeOpenID, oidcprovider.ScopeOffline},
		"mobile",
	)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/oauth/oidc/token", strings.NewReader(
		url.Values{
			"grant_type": {"authorization_code"}, "client_id": {client.ID},
			oauthCodeParameter: {code}, "redirect_uri": {client.RedirectURIs[0]},
			"code_verifier": {"invalid-verifier"},
		}.Encode(),
	))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("invalid verifier response status=%d headers=%v body=%s",
			response.Code, response.Header(), response.Body.String())
	}

	code, err = provider.Authorize(
		context.Background(), client.ID, client.RedirectURIs[0], challenge,
		"nonce-2",
		actor.Actor{Email: identity.Email, MemberID: identity.Subject, Role: identity.Role, Apps: identity.Apps},
		[]string{oidcprovider.ScopeOpenID, oidcprovider.ScopeOffline},
		"mobile",
	)
	if err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodPost, "/oauth/oidc/token", strings.NewReader(
		url.Values{
			"grant_type": {"authorization_code"}, "client_id": {client.ID},
			oauthCodeParameter: {code}, "redirect_uri": {client.RedirectURIs[0]},
			"code_verifier": {verifier},
		}.Encode(),
	))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" ||
		response.Header().Get("Pragma") != "no-cache" {
		t.Fatalf("token response status=%d headers=%v body=%s",
			response.Code, response.Header(), response.Body.String())
	}

	var body map[string]any
	if err = json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	if body["access_token"] == "" || body["id_token"] == "" || body["refresh_token"] == "" ||
		body["token_type"] != "Bearer" || body["expires_in"] != float64(900) {
		t.Fatalf("token response missing expected OIDC values: %#v", body)
	}

	if strings.Contains(response.Body.String(), verifier) || strings.Contains(response.Body.String(), code) {
		t.Fatal("token response echoed a verifier or authorization code")
	}

	request = httptest.NewRequest(
		http.MethodPost,
		"/oauth/oidc/token?code=must-not-be-accepted-or-logged",
		strings.NewReader("grant_type=authorization_code"),
	)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest ||
		strings.Contains(response.Body.String(), "must-not-be-accepted-or-logged") {
		t.Fatalf("sensitive query parameter accepted or echoed: %d %s", response.Code, response.Body.String())
	}
}

func TestOIDCRevocationHTTPRequiresGrantCapabilityAndBoundsAck(t *testing.T) {
	gin.SetMode(gin.TestMode)

	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	client := oidcclient.Client{ID: "app:chores", Key: "chores"}
	repository := newOIDCHTTPRepository()
	keys := oidcprovider.NewSigningKeyManager(oidcHTTPKeys{
		key: oidcprovider.SigningKey{ID: "revocation-kid", Private: private},
	}).WithClock(func() time.Time { return now })
	provider := oidcprovider.NewService(
		repository, oidcHTTPApplications{client: client},
		oidcHTTPIdentities{identity: oidcprovider.Identity{}}, keys,
	).WithClock(func() time.Time { return now }).
		WithIssuer(func() string { return "https://girdra.example" })
	handler := &Handler{
		oidcProvider: provider, runtime: oidcTestRuntime(t),
		securityAudit: securityaudit.NewService(&oauthAuditRepository{}),
	}
	router := gin.New()
	router.POST("/api/auth/oidc-grants/:clientKey/:grantId/revoke", func(c *gin.Context) {
		c.Request = c.Request.WithContext(actor.With(c.Request.Context(), actor.Actor{
			Email: "member@example.test", MemberID: "member-01",
			Role: actor.RoleMember, Apps: []string{"chores"},
		}))
		c.Next()
	}, handler.revokeOIDCGrant)
	setIssuer := func(c *gin.Context) {
		c.Set("oidc_issuer", "https://girdra.example")
		c.Next()
	}
	router.GET("/oauth/oidc/revocations", setIssuer, handler.oidcRevocations)
	router.POST("/oauth/oidc/revocations/:eventId/ack", setIssuer, handler.oidcRevocationAck)

	request := httptest.NewRequest(http.MethodPost,
		"/api/auth/oidc-grants/chores/grant-01/revoke", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("member's own credential revocation status=%d body=%s", response.Code, response.Body)
	}

	//nolint:tagliatelle // JWT claim names are protocol-defined.
	claims := struct {
		Issuer    string `json:"iss"`
		Subject   string `json:"sub"`
		Audience  string `json:"aud"`
		ExpiresAt int64  `json:"exp"`
		TokenID   string `json:"jti"`
		TokenUse  string `json:"token_use"`
	}{
		Issuer: "https://girdra.example", Subject: "member-01",
		Audience: "chores", ExpiresAt: now.Add(time.Hour).Unix(),
		TokenID: "grant-01", TokenUse: oidcprovider.GrantUse,
	}

	token, _, err := keys.SignWithKeyID(context.Background(), claims)
	if err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodGet, "/oauth/oidc/revocations?cursor=0&limit=1", nil)
	request.Header.Set("Authorization", "Bearer "+token)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "grant-01") {
		t.Fatalf("signed grant reconciliation status=%d body=%s", response.Code, response.Body)
	}

	var page oidcprovider.RevocationPage
	if err = json.Unmarshal(response.Body.Bytes(), &page); err != nil || len(page.Events) != 1 {
		t.Fatalf("decode reconciliation page=%+v error=%v", page, err)
	}

	// The same signed claims are not a reconciliation capability unless they
	// carry the dedicated offline-grant token_use value.
	for _, tokenUse := range []string{oidcprovider.AccessTokenUse, oidcprovider.IDTokenUse, ""} {
		claims.TokenUse = tokenUse

		ordinaryOIDCToken, _, signErr := keys.SignWithKeyID(context.Background(), claims)
		if signErr != nil {
			t.Fatal(signErr)
		}

		request = httptest.NewRequest(http.MethodGet, "/oauth/oidc/revocations", nil)
		request.Header.Set("Authorization", "Bearer "+ordinaryOIDCToken)

		response = httptest.NewRecorder()
		router.ServeHTTP(response, request)

		if response.Code != http.StatusUnauthorized {
			t.Fatalf("token_use %q accepted as grant capability: status=%d body=%s",
				tokenUse, response.Code, response.Body)
		}
	}

	claims.TokenUse = oidcprovider.GrantUse

	request = httptest.NewRequest(http.MethodPost,
		"/oauth/oidc/revocations/"+page.Events[0].EventID+"/ack", nil)
	request.Header.Set("Authorization", "Bearer "+token)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("acknowledgement status=%d body=%s", response.Code, response.Body)
	}

	request = httptest.NewRequest(http.MethodGet, "/oauth/oidc/revocations", nil)
	request.Header.Set("Authorization", "Bearer invalid")

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("invalid capability status=%d body=%s", response.Code, response.Body)
	}

	claims.Audience = "different-app"

	otherAudience, _, err := keys.SignWithKeyID(context.Background(), claims)
	if err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodGet, "/oauth/oidc/revocations", nil)
	request.Header.Set("Authorization", "Bearer "+otherAudience)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong-audience capability status=%d body=%s", response.Code, response.Body)
	}

	claims.Audience = "chores"
	claims.ExpiresAt = now.Add(-time.Second).Unix()

	expired, _, err := keys.SignWithKeyID(context.Background(), claims)
	if err != nil {
		t.Fatal(err)
	}

	request = httptest.NewRequest(http.MethodGet, "/oauth/oidc/revocations", nil)
	request.Header.Set("Authorization", "Bearer "+expired)

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expired capability status=%d body=%s", response.Code, response.Body)
	}

	request = httptest.NewRequest(http.MethodPost,
		"/api/auth/oidc-grants/chores/grant-forged/revoke",
		strings.NewReader(`{"subject":"another-member"}`))
	request.Header.Set("Content-Type", "application/json")

	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("member subject substitution status=%d body=%s", response.Code, response.Body)
	}
}

type oidcHTTPSettingsRepository struct{ value settings.RuntimeSettings }

func (r oidcHTTPSettingsRepository) Get(context.Context) (settings.RuntimeSettings, error) {
	return r.value, nil
}

func (r oidcHTTPSettingsRepository) Save(
	_ context.Context,
	value settings.RuntimeSettings,
) (settings.RuntimeSettings, error) {
	return value, nil
}

type oidcHTTPSettingsBuilder struct{}

func (oidcHTTPSettingsBuilder) Build(context.Context, settings.State) (any, error) {
	return nil, nil
}

type oidcHTTPClock struct{}

func (oidcHTTPClock) Now() time.Time { return time.Now().UTC() }

func oidcTestRuntime(t *testing.T) *settings.Controller {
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
		oidcHTTPSettingsBuilder{}, zap.NewNop(), settings.EnvironmentTest,
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	return controller
}
