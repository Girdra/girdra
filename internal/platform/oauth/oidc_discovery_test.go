package oauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/NyeKo-ItL/jwt"
	"github.com/gin-gonic/gin"
	"go.girdra.dev/girdra/internal/oidcprovider"
)

type fixedOIDCSigningKeyStore struct {
	key oidcprovider.SigningKey
}

//nolint:tagliatelle // OIDC discovery field names are protocol-defined.
type oidcDiscoveryDocument struct {
	Issuer        string   `json:"issuer"`
	Authorization string   `json:"authorization_endpoint"`
	Token         string   `json:"token_endpoint"`
	UserInfo      string   `json:"userinfo_endpoint"`
	Revocation    string   `json:"revocation_endpoint"`
	JWKS          string   `json:"jwks_uri"`
	Algorithms    []string `json:"id_token_signing_alg_values_supported"`
	Scopes        []string `json:"scopes_supported"`
	Claims        []string `json:"claims_supported"`
}

func (s fixedOIDCSigningKeyStore) Current(
	context.Context,
	time.Time,
) (oidcprovider.SigningKeyState, []oidcprovider.SigningKey, error) {
	return oidcprovider.SigningKeyState{
			CurrentID: s.key.ID, RotateAt: time.Now().Add(time.Hour),
		},
		[]oidcprovider.SigningKey{s.key}, nil
}

func TestOIDCDiscoveryAndJWKSVerifyWithTheProjectFetcher(t *testing.T) {
	gin.SetMode(gin.TestMode)

	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	key := oidcprovider.SigningKey{ID: "house-oidc-42", Private: private}
	keys := oidcprovider.NewSigningKeyManager(fixedOIDCSigningKeyStore{key: key})
	provider := oidcprovider.NewService(nil, nil, nil, keys)
	handler := &Handler{oidcProvider: provider}

	var issuer string

	router := gin.New()
	router.GET("/.well-known/openid-configuration", func(c *gin.Context) {
		c.Set("oidc_issuer", issuer)
		handler.oidcMetadata(c)
	})
	router.GET("/.well-known/jwks.json", handler.oidcJWKS)

	server := httptest.NewTLSServer(router)
	defer server.Close()

	// The project fetcher requires HTTPS and rejects local/private targets by
	// default. This test TLS server is explicitly allow-listed below.
	issuer = server.URL
	httpPolicy := func(*url.URL) error { return nil }
	client := server.Client()

	metadataResponse, err := client.Get(issuer + "/.well-known/openid-configuration")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = metadataResponse.Body.Close() }()

	var metadata oidcDiscoveryDocument
	if err = json.NewDecoder(metadataResponse.Body).Decode(&metadata); err != nil {
		t.Fatal(err)
	}

	if metadataResponse.StatusCode != http.StatusOK ||
		metadata.Issuer != issuer ||
		metadata.Authorization != issuer+"/oauth/oidc/authorize" ||
		metadata.Token != issuer+"/oauth/oidc/token" ||
		metadata.UserInfo != issuer+"/oauth/oidc/userinfo" ||
		metadata.Revocation != issuer+"/oauth/oidc/revoke" ||
		metadata.JWKS != issuer+"/.well-known/jwks.json" {
		t.Fatalf("OIDC metadata = %#v status=%d", metadata, metadataResponse.StatusCode)
	}

	if len(metadata.Algorithms) != 1 || metadata.Algorithms[0] != "EdDSA" {
		t.Fatalf("OIDC signing algorithms = %#v", metadata.Algorithms)
	}

	if !slices.Contains(metadata.Claims, "roles") {
		t.Fatalf("OIDC claims_supported omitted roles: %#v", metadata.Claims)
	}

	for _, scope := range []string{
		oidcprovider.ScopeOpenID, oidcprovider.ScopeProfile, oidcprovider.ScopeEmail,
		oidcprovider.ScopeApps,
	} {
		if !slices.Contains(metadata.Scopes, scope) {
			t.Errorf("missing OIDC scope %q from discovery: %#v", scope, metadata.Scopes)
		}
	}

	if slices.Contains(metadata.Scopes, "girdra.read") || slices.Contains(metadata.Scopes, "girdra.write") {
		t.Fatalf("MCP scopes leaked into OIDC metadata: %#v", metadata.Scopes)
	}

	jwksURI, err := jwt.DiscoverJWKSURI(context.Background(), issuer, client, httpPolicy)
	if err != nil {
		t.Fatal(err)
	}

	fetcher := jwt.NewKeyFetcher(
		jwksURI,
		jwt.WithHTTPClient(client),
		jwt.WithURLPolicy(httpPolicy),
	)
	if err = fetcher.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	token, err := keys.Sign(context.Background(), map[string]any{
		"iss": issuer, "aud": "chores", "sub": "member-1",
		"exp": time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}

	var claims struct {
		Subject string `json:"sub"`
	}
	if err = jwt.Parse(
		context.Background(), token, &claims, fetcher,
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm),
		jwt.WithIssuer(issuer),
		jwt.WithAudience("chores"),
		jwt.WithClock(time.Now),
	); err != nil {
		t.Fatalf("JWKS-fetched token verification failed: %v", err)
	}

	if claims.Subject != "member-1" {
		t.Fatalf("verified subject = %q", claims.Subject)
	}

	wrongKID, err := jwt.Sign(
		map[string]any{
			"iss": issuer, "aud": "chores", "sub": "member-1",
			"exp": time.Now().Add(time.Minute).Unix(),
		},
		testEdDSASigner{key: key, kid: "unknown-kid"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if err = jwt.Parse(
		context.Background(), wrongKID, &claims, fetcher,
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm), jwt.WithIssuer(issuer),
		jwt.WithAudience("chores"),
	); err == nil {
		t.Fatal("token with unknown kid was accepted")
	}

	wrongAlgorithmSigner, err := jwt.NewEd25519Signer(private, key.ID)
	if err != nil {
		t.Fatal(err)
	}

	wrongAlgorithm, err := jwt.Sign(
		map[string]any{
			"iss": issuer, "aud": "chores", "sub": "member-1",
			"exp": time.Now().Add(time.Minute).Unix(),
		},
		wrongAlgorithmSigner,
	)
	if err != nil {
		t.Fatal(err)
	}

	if err = jwt.Parse(
		context.Background(), wrongAlgorithm, &claims, fetcher,
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm), jwt.WithIssuer(issuer),
		jwt.WithAudience("chores"),
	); err == nil {
		t.Fatal("token with non-discovered algorithm was accepted")
	}
}

func TestOIDCRateLimiterAppliesPerOperationAndWindow(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	limiter := newOIDCRateLimiter()
	limiter.now = func() time.Time { return now }

	first := limiter.allow("token\x00192.0.2.1", 2)
	second := limiter.allow("token\x00192.0.2.1", 2)

	third := limiter.allow("token\x00192.0.2.1", 2)
	if !first || !second || third {
		t.Fatal("token rate limit did not stop the third request")
	}

	if !limiter.allow("userinfo\x00192.0.2.1", 2) {
		t.Fatal("one OIDC endpoint unexpectedly consumed another endpoint's budget")
	}

	now = now.Add(time.Minute)

	if !limiter.allow("token\x00192.0.2.1", 2) {
		t.Fatal("rate limit did not reset after its window")
	}
}

type testEdDSASigner struct {
	key oidcprovider.SigningKey
	kid string
}

func (s testEdDSASigner) Algorithm() jwt.Algorithm { return oidcprovider.OIDCSigningAlgorithm }
func (s testEdDSASigner) KeyID() string            { return s.kid }
func (s testEdDSASigner) Sign(input []byte) ([]byte, error) {
	return ed25519.Sign(s.key.Private, input), nil
}
