package oidcprovider_test

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NyeKo-ItL/jwt"
	"go.girdra.dev/girdra/internal/oidcprovider"
)

type memorySigningKeyStore struct {
	mu    sync.Mutex
	state oidcprovider.SigningKeyState
}

func (s *memorySigningKeyStore) Current(
	_ context.Context,
	now time.Time,
) (oidcprovider.SigningKeyState, []oidcprovider.SigningKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.state.CurrentID == "" {
		s.state = oidcprovider.SigningKeyState{
			CurrentID: "house-oidc-1", RotateAt: now.Add(oidcprovider.SigningRotationPeriod),
		}
	}

	if !s.state.RotateAt.After(now) {
		s.state.PreviousID = s.state.CurrentID
		s.state.PreviousUntil = now.Add(oidcprovider.SigningOverlapWindow)
		s.state.CurrentID = nextKeyID(s.state.CurrentID)
		s.state.RotateAt = now.Add(oidcprovider.SigningRotationPeriod)
	}

	ids := []string{s.state.CurrentID}
	if s.state.PreviousID != "" && now.Before(s.state.PreviousUntil) {
		ids = append(ids, s.state.PreviousID)
	}

	keys := make([]oidcprovider.SigningKey, 0, len(ids))
	for _, id := range ids {
		keys = append(keys, oidcprovider.SigningKey{ID: id, Private: privateForKeyID(id)})
	}

	return s.state, keys, nil
}

func (s *memorySigningKeyStore) Retained(
	_ context.Context,
	keyID string,
) (oidcprovider.SigningKey, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	const prefix = "house-oidc-"
	if !strings.HasPrefix(keyID, prefix) {
		return oidcprovider.SigningKey{}, false, nil
	}

	version, err := strconv.Atoi(strings.TrimPrefix(keyID, prefix))
	if err != nil {
		return oidcprovider.SigningKey{}, false, nil
	}

	current, err := strconv.Atoi(strings.TrimPrefix(s.state.CurrentID, prefix))
	if err != nil || version < 1 || version > current {
		return oidcprovider.SigningKey{}, false, nil
	}

	return oidcprovider.SigningKey{ID: keyID, Private: privateForKeyID(keyID)}, true, nil
}

func privateForKeyID(id string) ed25519.PrivateKey {
	digest := sha256.Sum256([]byte(id))

	return ed25519.NewKeyFromSeed(digest[:])
}

func nextKeyID(current string) string {
	var version int

	_, _ = fmt.Sscanf(current, "house-oidc-%d", &version)

	return fmt.Sprintf("house-oidc-%d", version+1)
}

func TestSigningKeysSurviveManagerRestartAndRotateAcrossInstances(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	store := &memorySigningKeyStore{}
	first := oidcprovider.NewSigningKeyManager(store).WithClock(func() time.Time { return now })
	second := oidcprovider.NewSigningKeyManager(store).WithClock(func() time.Time { return now })

	one, err := first.JWKS(ctx)
	if err != nil {
		t.Fatal(err)
	}

	oneKeys, err := first.PublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}

	token, err := first.Sign(ctx, map[string]any{
		"iss": "https://girdra.example", "aud": "app:chores",
		"sub": "member-1", "exp": now.Add(15 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}

	verifyJWKS(t, ctx, token, oneKeys[0], now)

	restarted, err := second.JWKS(ctx)
	if err != nil {
		t.Fatal(err)
	}

	restartedKeys, err := second.PublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}

	oneJSON, err := json.Marshal(one)
	if err != nil {
		t.Fatal(err)
	}

	restartedJSON, err := json.Marshal(restarted)
	if err != nil {
		t.Fatal(err)
	}

	if len(oneKeys) != len(restartedKeys) || oneKeys[0].Kid != restartedKeys[0].Kid {
		t.Fatalf("restarted instance published a different key: %#v vs %#v", one, restarted)
	}

	if string(oneJSON) != string(restartedJSON) || strings.Contains(string(oneJSON), `"d"`) {
		t.Fatalf("restart changed or exposed private JWKS material: %s vs %s", oneJSON, restartedJSON)
	}

	store.mu.Lock()
	store.state.RotateAt = now
	store.mu.Unlock()

	rotated, err := second.JWKS(ctx)
	if err != nil {
		t.Fatal(err)
	}

	keys, err := second.PublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(keys) != 2 || keys[0].Kid == keys[1].Kid {
		t.Fatalf("keys during overlap = %#v, want active and previous", keys)
	}

	rotatedJSON, err := json.Marshal(rotated)
	if err != nil || strings.Contains(string(rotatedJSON), `"d"`) {
		t.Fatalf("rotation JWKS serialization err=%v output=%s", err, rotatedJSON)
	}

	now = now.Add(17 * time.Minute)

	expiredKeys, err := first.PublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if got := len(expiredKeys); got != 1 {
		t.Fatalf("keys after prior tokens expire = %d, want 1", got)
	}
}

func TestRetainedSigningKeyVerifiesUnexpiredGrantAfterJWKSRotationWindow(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	now := start
	store := &memorySigningKeyStore{}
	manager := oidcprovider.NewSigningKeyManager(store).WithClock(func() time.Time { return now })
	claims := struct {
		Issuer    string `json:"iss"`
		Subject   string `json:"sub"`
		Audience  string `json:"aud"`
		ExpiresAt int64  `json:"exp"`
		TokenID   string `json:"jti"`
	}{
		Issuer: "https://girdra.example", Subject: "member-01",
		Audience: "chores", ExpiresAt: start.Add(60 * 24 * time.Hour).Unix(),
		TokenID: "grant-stable",
	}

	token, keyID, err := manager.SignWithKeyID(ctx, claims)
	if err != nil || keyID != "house-oidc-1" {
		t.Fatalf("sign grant with initial key: kid=%q error=%v", keyID, err)
	}

	now = start.Add(31 * 24 * time.Hour)

	if _, err = manager.JWKS(ctx); err != nil {
		t.Fatal(err)
	}

	now = now.Add(17 * time.Minute)

	var verified struct {
		TokenID string `json:"jti"`
	}

	err = jwt.Parse(
		ctx, token, &verified, manager,
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm),
		jwt.WithIssuer("https://girdra.example"),
		jwt.WithAudience("chores"),
		jwt.WithRequiredClaims("exp", "sub", "aud", "jti"),
		jwt.WithClock(func() time.Time { return now }),
	)
	if err != nil || verified.TokenID != "grant-stable" {
		t.Fatalf("grant signed by retained key was not verifiable before exp: claims=%+v error=%v", verified, err)
	}

	jwks, err := manager.JWKS(ctx)
	if err != nil {
		t.Fatal(err)
	}

	encoded, err := json.Marshal(jwks)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(encoded), `"kid":"house-oidc-1"`) {
		t.Fatalf("expired-overlap historical key was republished in JWKS: %s", encoded)
	}
}

func verifyJWKS(t *testing.T, ctx context.Context, token string, key jwt.Key, now time.Time) {
	t.Helper()

	var claims struct {
		Subject string `json:"sub"`
	}

	err := jwt.Parse(
		ctx, token, &claims, jwt.StaticKeyProvider(key),
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm),
		jwt.WithIssuer("https://girdra.example"),
		jwt.WithAudience("app:chores"),
		jwt.WithClock(func() time.Time { return now }),
	)
	if err != nil || claims.Subject != "member-1" {
		t.Fatalf("JWKS verification claims=%#v error=%v", claims, err)
	}
}
