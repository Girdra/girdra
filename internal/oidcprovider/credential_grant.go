package oidcprovider

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/NyeKo-ItL/jwt"
)

const (
	GrantUse          = "credential_grant"
	maxGrantValues    = 64
	maxGrantValueSize = 256
)

var ErrInvalidCredentialGrant = errors.New("invalid OIDC credential grant")

// CredentialGrantPolicy is the persisted policy snapshot used by issuance.
// The request cannot choose or override policy fields.
type CredentialGrantPolicy struct {
	MaxTTL            time.Duration
	Version           uint64
	RevocationVersion uint64
	AllowedRPIDs      []string
	AllowedClaims     []string
	AllowedScopes     []string
	AllowedActions    []string
}

// CredentialGrantPolicyReader loads the persisted policy for a registered app.
// Implementations should reject an unknown, disabled, or unconfigured app.
type CredentialGrantPolicyReader interface {
	CredentialGrantPolicy(context.Context, string) (CredentialGrantPolicy, error)
}

// CredentialGrantRequest is the stable issuance contract shared with the
// authorization endpoint. RequestedTTL is clamped to Policy.MaxTTL.
type CredentialGrantRequest struct {
	ClientKey            string
	Subject              string
	RequestedTTL         time.Duration
	PolicyVersion        uint64
	Claims               []string
	Scopes               []string
	Actions              []string
	CredentialID         string
	CredentialThumbprint string
	RPID                 string
}

// CredentialGrantClaims is the signed, offline-verifiable grant payload.
// CredentialThumbprint uses the RFC 7638 SHA-256 JWK thumbprint encoding.
//
//nolint:tagliatelle // JWT claim names are protocol-defined.
type CredentialGrantClaims struct {
	Issuer               string   `json:"iss"`
	Audience             string   `json:"aud"`
	Subject              string   `json:"sub"`
	Claims               []string `json:"claims"`
	Scopes               []string `json:"scopes"`
	Actions              []string `json:"actions"`
	RPID                 string   `json:"rp_id"`
	CredentialID         string   `json:"credential_id"`
	CredentialThumbprint string   `json:"cnf_jkt"`
	IssuedAt             int64    `json:"iat"`
	ExpiresAt            int64    `json:"exp"`
	TokenID              string   `json:"jti"`
	PolicyVersion        uint64   `json:"policy_version"`
	RevocationVersion    uint64   `json:"revocation_version"`
	TokenUse             string   `json:"token_use"`
}

// IssueCredentialGrant signs a bounded grant with Girdra's existing EdDSA
// signing-key manager. It never creates or returns private credential keys.
func (s *Service) IssueCredentialGrant(
	ctx context.Context,
	issuer string,
	request CredentialGrantRequest,
	policy CredentialGrantPolicy,
) (string, error) {
	if s == nil || s.keys == nil || policy.Version == 0 || policy.MaxTTL <= 0 ||
		request.RequestedTTL <= 0 || request.ClientKey == "" || request.Subject == "" ||
		request.CredentialID == "" || len(request.CredentialID) > 512 ||
		!validPolicyValues(policy.AllowedClaims) || !validPolicyValues(policy.AllowedScopes) ||
		!validPolicyValues(policy.AllowedActions) || !validAllowedRPIDs(policy.AllowedRPIDs) ||
		!slices.Contains(policy.AllowedRPIDs, request.RPID) || !validRPID(request.RPID) ||
		!validThumbprint(request.CredentialThumbprint) {
		return "", ErrInvalidCredentialGrant
	}

	issuer = strings.TrimSuffix(strings.TrimSpace(issuer), "/")
	if !strings.HasPrefix(issuer, "https://") {
		return "", ErrInvalidCredentialGrant
	}

	claims, ok := normalizeGrantValues(request.Claims)
	if !ok {
		return "", ErrInvalidCredentialGrant
	}

	scopes, ok := normalizeGrantValues(request.Scopes)
	if !ok {
		return "", ErrInvalidCredentialGrant
	}

	actions, ok := normalizeGrantValues(request.Actions)
	if !ok {
		return "", ErrInvalidCredentialGrant
	}

	if len(claims)+len(scopes)+len(actions) == 0 {
		return "", ErrInvalidCredentialGrant
	}

	if !grantValuesAllowed(claims, policy.AllowedClaims) ||
		!grantValuesAllowed(scopes, policy.AllowedScopes) ||
		!grantValuesAllowed(actions, policy.AllowedActions) {
		return "", ErrInvalidCredentialGrant
	}

	ttl := min(request.RequestedTTL, policy.MaxTTL)
	now := s.now().UTC()
	expires := now.Add(ttl).Unix()
	issuedAt := now.Unix()
	// JWT NumericDate has whole-second precision. Flooring exp ensures the
	// token never outlives the policy, including at a fractional-second edge.
	if issuedAt <= 0 || expires <= issuedAt {
		return "", ErrInvalidCredentialGrant
	}

	tokenID := uuid.NewV7().String()

	token, err := s.keys.Sign(ctx, CredentialGrantClaims{
		Issuer: issuer, Audience: request.ClientKey, Subject: request.Subject,
		Claims: claims, Scopes: scopes, Actions: actions,
		CredentialID:         request.CredentialID,
		CredentialThumbprint: request.CredentialThumbprint,
		RPID:                 request.RPID,
		IssuedAt:             issuedAt, ExpiresAt: expires, TokenID: tokenID,
		PolicyVersion: policy.Version, RevocationVersion: policy.RevocationVersion,
		TokenUse: GrantUse,
	})
	if err != nil {
		return "", err
	}

	return token, nil
}

// IssueCredentialGrantFromPolicy ensures the request's TTL is bounded by the
// application's persisted policy rather than caller-supplied policy values.
func (s *Service) IssueCredentialGrantFromPolicy(
	ctx context.Context,
	issuer string,
	request CredentialGrantRequest,
	policies CredentialGrantPolicyReader,
) (string, error) {
	if policies == nil || request.ClientKey == "" {
		return "", ErrInvalidCredentialGrant
	}

	policy, err := policies.CredentialGrantPolicy(ctx, request.ClientKey)
	if err != nil || request.PolicyVersion == 0 || policy.Version != request.PolicyVersion {
		return "", ErrInvalidCredentialGrant
	}

	return s.IssueCredentialGrant(ctx, issuer, request, policy)
}

// ProofVerifier verifies application-specific proof of possession. In a
// WebAuthn integration this must verify the assertion using the application's
// RP ID and origin; it must not treat a Girdra grant as making credentials
// portable across RP IDs.
type ProofVerifier interface {
	VerifyCredentialProof(
		context.Context,
		CredentialGrantClaims,
		string, // challenge
		[]byte, // credential proof/assertion
	) error
}

// CredentialGrantVerifier checks a preloaded local key set and never fetches
// JWKS or calls Girdra. Refreshing trusted keys is the caller's separate,
// online key-management operation.
type CredentialGrantVerifier struct {
	issuer string
	now    func() time.Time
	keys   jwt.KeyProvider
	proof  ProofVerifier
}

func NewCredentialGrantVerifier(
	issuer string,
	publicKeys []jwt.Key,
	proof ProofVerifier,
) (*CredentialGrantVerifier, error) {
	issuer = strings.TrimSuffix(strings.TrimSpace(issuer), "/")
	if !strings.HasPrefix(issuer, "https://") || len(publicKeys) == 0 || proof == nil {
		return nil, ErrInvalidCredentialGrant
	}

	byID := make(map[string]jwt.Key, len(publicKeys))
	for _, key := range publicKeys {
		publicKey, keyErr := key.PublicKey()

		edKey, isEd25519 := publicKey.(ed25519.PublicKey)
		if key.Kid == "" || key.Kty != jwt.KeyTypeOKP ||
			key.Use != oidcSigningKeyUse || key.Alg != string(OIDCSigningAlgorithm) ||
			keyErr != nil || !isEd25519 || len(edKey) != ed25519.PublicKeySize ||
			byID[key.Kid].Kid != "" {
			return nil, ErrInvalidCredentialGrant
		}

		byID[key.Kid] = key
	}

	return &CredentialGrantVerifier{
		issuer: issuer, now: func() time.Time { return time.Now().UTC() },
		keys: localGrantKeys(byID), proof: proof,
	}, nil
}

func (v *CredentialGrantVerifier) WithClock(clock func() time.Time) *CredentialGrantVerifier {
	v.now = clock

	return v
}

func (v *CredentialGrantVerifier) Verify(
	ctx context.Context,
	token, expectedAudience, expectedSubject, challenge string,
	proof []byte,
) (CredentialGrantClaims, error) {
	if v == nil || v.keys == nil || v.proof == nil ||
		token == "" || expectedAudience == "" || expectedSubject == "" ||
		challenge == "" || len(challenge) > 1024 || len(proof) == 0 {
		return CredentialGrantClaims{}, ErrInvalidCredentialGrant
	}

	var claims CredentialGrantClaims

	err := jwt.Parse(
		ctx, token, &claims, v.keys,
		jwt.WithAllowedAlgorithms(OIDCSigningAlgorithm),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(expectedAudience),
		jwt.WithRequiredClaims(
			"iss", "aud", "sub", "exp", "iat", "jti", "claims", "scopes",
			"actions", "credential_id", "cnf_jkt", "rp_id", "policy_version",
			"revocation_version", "token_use",
		),
		jwt.WithClock(v.now),
	)
	if err != nil {
		return CredentialGrantClaims{}, fmt.Errorf(
			"%w: signature or registered claim validation",
			ErrInvalidCredentialGrant,
		)
	}

	if claims.Audience != expectedAudience || claims.Subject != expectedSubject ||
		claims.TokenUse != GrantUse || claims.PolicyVersion == 0 ||
		claims.TokenID == "" || claims.CredentialID == "" ||
		!validThumbprint(claims.CredentialThumbprint) ||
		!validRPID(claims.RPID) ||
		claims.IssuedAt <= 0 || claims.ExpiresAt <= claims.IssuedAt ||
		!validGrantValues(claims.Claims) || !validGrantValues(claims.Scopes) ||
		!validGrantValues(claims.Actions) ||
		len(claims.Claims)+len(claims.Scopes)+len(claims.Actions) == 0 {
		return CredentialGrantClaims{}, ErrInvalidCredentialGrant
	}

	now := v.now().UTC().Unix()
	if now < claims.IssuedAt || now >= claims.ExpiresAt {
		return CredentialGrantClaims{}, ErrInvalidCredentialGrant
	}

	if err = v.proof.VerifyCredentialProof(ctx, claims, challenge, proof); err != nil {
		return CredentialGrantClaims{}, ErrInvalidCredentialGrant
	}

	return claims, nil
}

type localGrantKeys map[string]jwt.Key

func (keys localGrantKeys) Lookup(_ context.Context, kid string) (jwt.Key, bool, error) {
	key, ok := keys[kid]

	return key, ok, nil
}

var _ jwt.KeyProvider = localGrantKeys{}

func validThumbprint(value string) bool {
	if len(value) != 43 {
		return false
	}

	raw, err := base64.RawURLEncoding.DecodeString(value)

	return err == nil && len(raw) == sha256.Size
}

func validRPID(value string) bool {
	return value != "" && len(value) <= 253 &&
		strings.TrimSpace(value) == value && !strings.ContainsAny(value, "/:@ \t\r\n")
}

func normalizeGrantValues(values []string) ([]string, bool) {
	if len(values) > maxGrantValues {
		return nil, false
	}

	seen := make(map[string]bool, len(values))

	result := append([]string{}, values...)
	for _, value := range result {
		if value == "" || len(value) > maxGrantValueSize ||
			strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\t") ||
			seen[value] {
			return nil, false
		}

		seen[value] = true
	}

	slices.Sort(result)

	return result, true
}

func validGrantValues(values []string) bool {
	normalized, ok := normalizeGrantValues(values)

	return ok && slices.Equal(values, normalized)
}

func grantValuesAllowed(requested, allowed []string) bool {
	allowedSet := make(map[string]bool, len(allowed))
	for _, value := range allowed {
		allowedSet[value] = true
	}

	for _, value := range requested {
		if !allowedSet[value] {
			return false
		}
	}

	return true
}

func validPolicyValues(values []string) bool {
	if len(values) > maxGrantValues {
		return false
	}

	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if value == "" || len(value) > maxGrantValueSize ||
			strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\t") ||
			seen[value] {
			return false
		}

		seen[value] = true
	}

	return true
}

func validAllowedRPIDs(values []string) bool {
	if len(values) > maxGrantValues {
		return false
	}

	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if !validRPID(value) || seen[value] {
			return false
		}

		seen[value] = true
	}

	return true
}
