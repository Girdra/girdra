package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"girdra.dev/girdra/internal/platform/config"
	"girdra.dev/girdra/internal/settings"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// fakeProvider is a minimal OIDC provider that signs the claims of the test.
type fakeProvider struct {
	*httptest.Server

	key    *rsa.PrivateKey
	claims map[string]any
	secret string
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	provider := &fakeProvider{key: key}
	mux := http.NewServeMux()
	answer := func(value func(*http.Request) any) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(value(r))
		}
	}
	mux.HandleFunc("/.well-known/openid-configuration", answer(func(*http.Request) any {
		return map[string]any{
			"issuer": provider.URL, "authorization_endpoint": provider.URL + "/authorize",
			"token_endpoint": provider.URL + "/token", "jwks_uri": provider.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		}
	}))
	mux.HandleFunc("/keys", answer(func(*http.Request) any {
		return map[string]any{"keys": []any{map[string]string{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}}
	}))
	mux.HandleFunc("/token", answer(func(r *http.Request) any {
		_, provider.secret, _ = r.BasicAuth()

		return map[string]any{
			"access_token": "access", "token_type": "Bearer", "expires_in": 60, "id_token": provider.idToken(t),
		}
	}))
	provider.Server = httptest.NewServer(mux)
	t.Cleanup(provider.Close)

	return provider
}

func (p *fakeProvider) idToken(t *testing.T) string {
	t.Helper()

	encode := func(value any) string {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Error(err)
		}

		return base64.RawURLEncoding.EncodeToString(raw)
	}
	signed := encode(map[string]string{"alg": "RS256", "kid": "k"}) + "." + encode(p.claims)
	digest := sha256.Sum256([]byte(signed))

	signature, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, digest[:])
	if err != nil {
		t.Error(err)
	}

	return signed + "." + base64.RawURLEncoding.EncodeToString(signature)
}

// useProvider replaces the settings of a fixture by a real runtime.
func (f *signInFixture) useProvider(builder *Builder, issuer string) {
	f.t.Helper()

	repository := &authRepo{value: settings.RuntimeSettings{
		OIDCIssuer: issuer, GoogleClientID: "client", GoogleClientSecret: "secret",
		GoogleRedirectURL: testOrigin + "/api/auth/callback", AllowedGoogleEmail: testOwner,
		SessionSecret: "a secret long enough for secure session cookies", AppDomain: "girdra.example",
	}}
	controller := settings.NewController(
		settings.NewService(repository, authClock{}), builder, zap.NewNop(), "test",
	)

	if err := controller.Initialize(f.t.Context()); err != nil {
		f.t.Fatal(err)
	}

	f.manager.controller = controller
}

// redirect follows no redirection and returns its target.
func (f *signInFixture) redirect(path string) *url.URL {
	f.t.Helper()

	request := httptest.NewRequest(http.MethodGet, path, nil)
	for _, cookie := range f.cookies {
		request.AddCookie(cookie)
	}

	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, request)

	if response.Code != http.StatusFound {
		f.t.Fatalf("%s = %d %s", path, response.Code, response.Body.String())
	}

	for _, cookie := range response.Result().Cookies() {
		f.cookies[cookie.Name] = cookie
	}

	target, err := url.Parse(response.Header().Get("Location"))
	if err != nil {
		f.t.Fatal(err)
	}

	return target
}

func TestOIDCSignInWithAnotherProvider(t *testing.T) {
	provider := newFakeProvider(t)

	for name, test := range map[string]struct {
		email    string
		verified any
		want     string
		sessions int
	}{
		"owner":            {testOwner, true, "/", 1},
		"member":           {testMember, true, "/", 1},
		"stranger":         {"stranger@example.com", true, notInvitedPath, 0},
		"unverified owner": {testOwner, false, "/connexion?erreur=email-non-verifie", 0},
		"no verification":  {testOwner, nil, "/connexion?erreur=email-non-verifie", 0},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSignInFixture(t, nil)
			f.useProvider(NewBuilder(config.Config{}), provider.URL)

			authorize := f.redirect("/api/auth/login")
			if !strings.HasPrefix(authorize.String(), provider.URL+"/authorize?") {
				t.Fatalf("authorize = %s", authorize)
			}

			provider.claims = map[string]any{
				"iss": provider.URL, "aud": "client", "sub": "1", "email": test.email,
				"nonce": authorize.Query().Get("nonce"),
				"iat":   time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
			}
			if test.verified != nil {
				provider.claims["email_verified"] = test.verified
			}

			target := f.redirect("/api/auth/callback?code=c&state=" + authorize.Query().Get("state"))
			if target.String() != test.want || f.active(test.email) != test.sessions || provider.secret != "secret" {
				t.Fatalf("target = %s, sessions = %d", target, f.active(test.email))
			}
		})
	}
}

func TestRefusedOIDCAddressKeepsTheReturnForAnotherMethod(t *testing.T) {
	const returnTo = "/oauth/authorize?client_id=x"

	provider := newFakeProvider(t)
	f := newSignInFixture(t, nil)
	f.useProvider(NewBuilder(config.Config{}), provider.URL)

	authorize := f.redirect("/api/auth/login?returnTo=" + url.QueryEscape(returnTo))
	provider.claims = map[string]any{
		"iss": provider.URL, "aud": "client", "sub": "1", "email": "stranger@example.com",
		"email_verified": true, "nonce": authorize.Query().Get("nonce"),
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
	}

	target := f.redirect("/api/auth/callback?code=c&state=" + authorize.Query().Get("state"))
	if target.Query().Get("erreur") != errorNotInvited || target.Query().Get("returnTo") != returnTo {
		t.Fatalf("target = %s", target)
	}
}

func TestSignInWithoutProviderGoesToTheLoginPage(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.router.GET("/oauth/authorize", f.manager.MCPLoginMiddleware(), func(*gin.Context) {
		t.Error("the authorization continued")
	})

	if target := f.redirect("/api/auth/login"); target.String() != "/connexion" {
		t.Fatalf("target = %s", target)
	}

	target := f.redirect("/oauth/authorize?client_id=x")
	if target.Path != "/connexion" || target.Query().Get("returnTo") != "/oauth/authorize?client_id=x" {
		t.Fatalf("target = %s", target)
	}
}

func TestProviderOutageKeepsTheOtherMethods(t *testing.T) {
	provider := newFakeProvider(t)
	builder := NewBuilder(config.Config{})
	calls := 0
	available := false
	builder.loadProvider = func(ctx context.Context, issuer string) (*oidc.Provider, error) {
		calls++

		if !available {
			return nil, errors.New("unreachable")
		}

		return oidc.NewProvider(ctx, issuer)
	}

	f := newSignInFixture(t, nil)
	f.setPassword(testOwner)
	f.useProvider(builder, provider.URL)

	for range 3 {
		target := f.redirect("/api/auth/login?returnTo=%2Foauth%2Fauthorize")
		if target.Query().Get("erreur") != errorOIDCUnavailable ||
			target.Query().Get("returnTo") != "/oauth/authorize" {
			t.Fatalf("target = %s", target)
		}
	}

	if calls != 1 {
		t.Fatalf("discoveries = %d, want one per delay", calls)
	}

	status, body := f.login(testOwner, testPassword)
	f.wantStatus(http.StatusOK, status, body)

	available = true
	builder.failedAt = time.Now().Add(-providerRetryDelay)

	for range 2 {
		if target := f.redirect("/api/auth/login"); !strings.HasPrefix(target.String(), provider.URL) {
			t.Fatalf("target = %s", target)
		}
	}

	if calls != 2 {
		t.Fatalf("discoveries = %d", calls)
	}
}

func TestBuilderUsesGoogleWithoutIssuer(t *testing.T) {
	builder := NewBuilder(config.Config{})

	var issuers []string

	builder.loadProvider = func(_ context.Context, issuer string) (*oidc.Provider, error) {
		issuers = append(issuers, issuer)

		return nil, errors.New("offline")
	}

	f := newSignInFixture(t, nil)
	f.useProvider(builder, "")

	if len(issuers) != 1 || issuers[0] != "https://accounts.google.com" {
		t.Fatalf("issuers = %v", issuers)
	}

	if err := builder.CheckIssuer(t.Context(), "https://id.example"); err == nil {
		t.Fatal("an issuer that does not answer was accepted")
	}
}
