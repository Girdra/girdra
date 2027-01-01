package oidcprovider_test

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/NyeKo-ItL/jwt"
	"go.girdra.dev/girdra/internal/oidcprovider"
)

type grantProofVerifier struct {
	publicKey    ed25519.PublicKey
	credentialID string
	rpID         string
}

func newGrantProofVerifier(credentialID, rpID string) (grantProofVerifier, string, []byte) {
	seed := sha256.Sum256([]byte("test credential key"))
	privateKey := ed25519.NewKeyFromSeed(seed[:])

	publicKey, ok := privateKey.Public().(ed25519.PublicKey)
	if !ok {
		panic("Ed25519 private key returned a different public key type")
	}

	thumbprint := sha256.Sum256(publicKey)

	return grantProofVerifier{publicKey: publicKey, credentialID: credentialID, rpID: rpID},
		base64.RawURLEncoding.EncodeToString(thumbprint[:]),
		ed25519.Sign(privateKey, []byte("challenge"))
}

type fixedGrantPolicyReader struct {
	clientKey string
	policy    oidcprovider.CredentialGrantPolicy
}

func (r fixedGrantPolicyReader) CredentialGrantPolicy(
	_ context.Context,
	clientKey string,
) (oidcprovider.CredentialGrantPolicy, error) {
	if clientKey != r.clientKey {
		return oidcprovider.CredentialGrantPolicy{}, oidcprovider.ErrInvalidCredentialGrant
	}

	return r.policy, nil
}

func (p grantProofVerifier) VerifyCredentialProof(
	_ context.Context,
	claims oidcprovider.CredentialGrantClaims,
	challenge string,
	proof []byte,
) error {
	thumbprint := sha256.Sum256(p.publicKey)
	if challenge != "challenge" || claims.CredentialID != p.credentialID ||
		claims.RPID != p.rpID ||
		claims.CredentialThumbprint != base64.RawURLEncoding.EncodeToString(thumbprint[:]) ||
		!ed25519.Verify(p.publicKey, []byte(challenge), proof) {
		return errors.New("invalid credential proof")
	}

	return nil
}

func TestCredentialGrantIsSignedBoundAndVerifiedOffline(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	store := &memorySigningKeyStore{}
	keys := oidcprovider.NewSigningKeyManager(store).WithClock(func() time.Time { return now })
	service := oidcprovider.NewService(nil, nil, nil, keys).WithClock(func() time.Time { return now })
	proofVerifier, thumbprint, proof := newGrantProofVerifier("credential-123", "app.example")
	// #nosec G101 -- fixture contains public credential metadata, not a secret.
	request := oidcprovider.CredentialGrantRequest{
		ClientKey: "registered-app", Subject: "user-123",
		RequestedTTL: 2 * time.Hour,
		Claims:       []string{"email", "name"}, Scopes: []string{"records:read"},
		Actions:      []string{"credential:authenticate"},
		CredentialID: "credential-123", CredentialThumbprint: thumbprint,
		RPID: "app.example",
	}
	policy := oidcprovider.CredentialGrantPolicy{
		MaxTTL: 30 * time.Minute, Version: 4, RevocationVersion: 8,
		AllowedRPIDs:  []string{"app.example"},
		AllowedClaims: []string{"email", "name"}, AllowedScopes: []string{"records:read"},
		AllowedActions: []string{"credential:authenticate"},
	}

	token, err := service.IssueCredentialGrant(ctx, "https://girdra.example/", request, policy)
	if err != nil {
		t.Fatal(err)
	}

	jwks, err := keys.JWKS(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if _, containsPrivateKey := jwks["d"]; containsPrivateKey {
		t.Fatal("JWKS exposed private key material")
	}

	publicKeys, err := keys.PublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}

	verifier, err := oidcprovider.NewCredentialGrantVerifier(
		"https://girdra.example", publicKeys, proofVerifier,
	)
	if err != nil {
		t.Fatal(err)
	}

	verifier.WithClock(func() time.Time { return now })

	if _, err = verifier.Verify(ctx, token, "registered-app", "user-123", "challenge", proof); err != nil {
		t.Fatalf("offline verify: %v", err)
	}

	claims, err := verifier.Verify(ctx, token, "registered-app", "user-123", "challenge", proof)
	if err != nil {
		t.Fatalf("repeat offline validation before exp: %v", err)
	}
	// Parse the already-verified payload only for assertions.
	if err = jwt.ParseInsecure(token, &claims); err != nil {
		t.Fatal(err)
	}

	if claims.ExpiresAt-claims.IssuedAt > int64(policy.MaxTTL.Seconds()) ||
		claims.PolicyVersion != policy.Version ||
		claims.RevocationVersion != policy.RevocationVersion ||
		claims.CredentialThumbprint != thumbprint ||
		claims.RPID != "app.example" ||
		claims.TokenUse != oidcprovider.GrantUse {
		t.Fatalf("grant claims violate policy/binding: %+v", claims)
	}

	if _, err = verifier.Verify(ctx, token, "other-app", "user-123", "challenge", proof); err == nil {
		t.Fatal("wrong audience accepted")
	}

	if _, err = verifier.Verify(ctx, token, "registered-app", "other-user", "challenge", proof); err == nil {
		t.Fatal("wrong subject accepted")
	}

	if _, err = verifier.Verify(ctx, token, "registered-app", "user-123", "challenge", []byte("bad")); err == nil {
		t.Fatal("invalid proof of possession accepted")
	}

	if _, err = verifier.Verify(ctx, token+"x", "registered-app", "user-123", "challenge", proof); err == nil {
		t.Fatal("tampered grant accepted")
	}

	now = time.Unix(claims.ExpiresAt, 0)

	if _, err = verifier.Verify(ctx, token, "registered-app", "user-123", "challenge", proof); err == nil {
		t.Fatal("grant accepted at its expiration instant")
	}
}

func TestCredentialGrantSubsecondAndExtremeRequestedTTLAreBounded(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	keys := oidcprovider.NewSigningKeyManager(&memorySigningKeyStore{}).
		WithClock(func() time.Time { return now })
	service := oidcprovider.NewService(nil, nil, nil, keys).WithClock(func() time.Time { return now })
	_, thumbprint, _ := newGrantProofVerifier("id", "app.example")
	request := oidcprovider.CredentialGrantRequest{
		ClientKey: "app", Subject: "subject", RequestedTTL: time.Nanosecond,
		Claims: []string{"email"}, CredentialID: "id",
		CredentialThumbprint: thumbprint,
		RPID:                 "app.example",
	}

	if _, err := service.IssueCredentialGrant(ctx, "https://girdra.example", request,
		oidcprovider.CredentialGrantPolicy{
			MaxTTL: time.Hour, Version: 1, RevocationVersion: 1,
			AllowedRPIDs: []string{"app.example"}, AllowedClaims: []string{"email"},
		}); err == nil {
		t.Fatal("sub-second grant that cannot be represented safely was issued")
	}

	epochService := oidcprovider.NewService(nil, nil, nil, keys).
		WithClock(func() time.Time { return time.Unix(0, 0).UTC() })
	if _, err := epochService.IssueCredentialGrant(ctx, "https://girdra.example", request,
		oidcprovider.CredentialGrantPolicy{
			MaxTTL: time.Hour, Version: 1, RevocationVersion: 1,
			AllowedRPIDs: []string{"app.example"}, AllowedClaims: []string{"email"},
		}); err == nil {
		t.Fatal("grant with epoch/invalid issued-at was issued")
	}

	request.RequestedTTL = time.Duration(1<<63 - 1)

	token, err := service.IssueCredentialGrant(ctx, "https://girdra.example", request,
		oidcprovider.CredentialGrantPolicy{
			MaxTTL: time.Hour, Version: 1, RevocationVersion: 1,
			AllowedRPIDs: []string{"app.example"}, AllowedClaims: []string{"email"},
		})
	if err != nil {
		t.Fatalf("extreme requested TTL should be safely clamped: %v", err)
	}

	var claims oidcprovider.CredentialGrantClaims
	if err = jwt.ParseInsecure(token, &claims); err != nil {
		t.Fatal(err)
	}

	if claims.ExpiresAt-claims.IssuedAt > int64(time.Hour.Seconds()) {
		t.Fatalf("extreme request escaped persisted policy: %+v", claims)
	}
}

func TestCredentialGrantLoadsPersistedPolicyAndRejectsUnapprovedRPID(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	keys := oidcprovider.NewSigningKeyManager(&memorySigningKeyStore{}).
		WithClock(func() time.Time { return now })
	service := oidcprovider.NewService(nil, nil, nil, keys).WithClock(func() time.Time { return now })
	digest := sha256.Sum256([]byte("public key"))
	request := oidcprovider.CredentialGrantRequest{
		PolicyVersion: 2,
		ClientKey:     "app", Subject: "subject", RequestedTTL: time.Hour,
		Scopes: []string{"read"}, CredentialID: "id",
		CredentialThumbprint: base64.RawURLEncoding.EncodeToString(digest[:]),
		RPID:                 "unapproved.example",
	}

	policy := fixedGrantPolicyReader{
		clientKey: "app",
		policy: oidcprovider.CredentialGrantPolicy{
			MaxTTL: time.Minute, Version: 2, RevocationVersion: 3,
			AllowedRPIDs: []string{"app.example"}, AllowedScopes: []string{"read"},
		},
	}
	if _, err := service.IssueCredentialGrantFromPolicy(ctx, "https://girdra.example", request, policy); err == nil {
		t.Fatal("unapproved RP ID accepted")
	}

	request.RPID = "app.example"

	request.PolicyVersion = 1
	if _, err := service.IssueCredentialGrantFromPolicy(ctx, "https://girdra.example", request, policy); err == nil {
		t.Fatal("changed policy accepted after consent")
	}

	request.PolicyVersion = 2

	token, err := service.IssueCredentialGrantFromPolicy(ctx, "https://girdra.example", request, policy)
	if err != nil {
		t.Fatalf("issue with persisted app policy: %v", err)
	}

	var claims oidcprovider.CredentialGrantClaims
	if err = jwt.ParseInsecure(token, &claims); err != nil {
		t.Fatal(err)
	}

	if claims.ExpiresAt-claims.IssuedAt > 60 || claims.PolicyVersion != 2 || claims.RevocationVersion != 3 {
		t.Fatalf("grant did not reflect the persisted policy: %+v", claims)
	}
}

func TestCredentialGrantVerificationUsesOnlyTheSuppliedJWKSKeys(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	store := &memorySigningKeyStore{}
	manager := oidcprovider.NewSigningKeyManager(store).WithClock(func() time.Time { return now })
	service := oidcprovider.NewService(nil, nil, nil, manager).WithClock(func() time.Time { return now })
	proofVerifier, thumbprint, proof := newGrantProofVerifier("id", "app.example")
	request := oidcprovider.CredentialGrantRequest{
		ClientKey: "app", Subject: "subject", RequestedTTL: time.Minute,
		Scopes: []string{"read"}, CredentialID: "id",
		CredentialThumbprint: thumbprint,
		RPID:                 "app.example",
	}

	token, err := service.IssueCredentialGrant(ctx, "https://girdra.example", request,
		oidcprovider.CredentialGrantPolicy{
			MaxTTL: time.Hour, Version: 1, RevocationVersion: 1,
			AllowedRPIDs: []string{"app.example"}, AllowedScopes: []string{"read"},
		})
	if err != nil {
		t.Fatal(err)
	}

	publicKeys, err := manager.PublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}

	verifier, err := oidcprovider.NewCredentialGrantVerifier(
		"https://girdra.example", publicKeys, proofVerifier,
	)
	if err != nil {
		t.Fatal(err)
	}

	verifier.WithClock(func() time.Time { return now })

	if _, err = verifier.Verify(ctx, token, "app", "subject", "challenge", proof); err != nil {
		var unverified map[string]any

		_ = jwt.ParseInsecure(token, &unverified)
		t.Fatalf("preloaded local JWKS key failed verification: %v claims=%#v", err, unverified)
	}

	store.mu.Lock()
	store.state.RotateAt = now
	store.mu.Unlock()

	rotatedKeys, err := manager.PublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(rotatedKeys) != 2 {
		t.Fatalf("overlap JWKS keys = %d, want active and previous", len(rotatedKeys))
	}

	rotatedVerifier, err := oidcprovider.NewCredentialGrantVerifier(
		"https://girdra.example", rotatedKeys, proofVerifier,
	)
	if err != nil {
		t.Fatal(err)
	}

	rotatedVerifier.WithClock(func() time.Time { return now })

	if _, err = rotatedVerifier.Verify(ctx, token, "app", "subject", "challenge", proof); err != nil {
		t.Fatalf("pre-rotation grant failed with rotation-overlap JWKS: %v", err)
	}

	unknownKeyVerifier, err := oidcprovider.NewCredentialGrantVerifier(
		"https://girdra.example", []jwt.Key{}, proofVerifier,
	)
	if err == nil || unknownKeyVerifier != nil {
		t.Fatal("verifier accepted an absent, untrusted key set")
	}
}
