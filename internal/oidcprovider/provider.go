package oidcprovider

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/NyeKo-ItL/jwt"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/oidcclient"
)

const (
	ScopeOpenID      = "openid"
	ScopeProfile     = "profile"
	ScopeEmail       = "email"
	ScopeApps        = "apps"
	ScopeOffline     = "offline_access"
	AuthorizationTTL = 5 * time.Minute
	RefreshTTL       = 90 * 24 * time.Hour
	AccessTokenUse   = "access_token"
	IDTokenUse       = "id_token"
)

var (
	ErrInvalidClient = errors.New("invalid OIDC client")
	ErrInvalidGrant  = errors.New("invalid OIDC grant")
	ErrDenied        = errors.New("OIDC application access denied")
	ErrRefreshReuse  = errors.New("OIDC refresh token reuse detected")
)

type AuthorizationCode struct {
	Hash, ClientKey, RedirectURI, Challenge, Nonce string
	Subject, Email, Name, Device                   string
	Apps, Scopes                                   []string
	CreatedAt, ExpiresAt                           time.Time
}

type Session struct {
	ID, ClientKey, Subject, Email, Name string
	Device                              string
	Apps, Scopes                        []string
	CreatedAt, ExpiresAt, LastUsedAt    time.Time
	RevokedAt                           *time.Time
}

type Repository interface {
	CreateCode(context.Context, AuthorizationCode) error
	ConsumeCode(context.Context, string, time.Time) (AuthorizationCode, error)
	CreateSession(context.Context, Session, string) error
	GetSession(context.Context, string) (Session, error)
	RotateRefresh(context.Context, string, string, time.Time) (Session, error)
	FindRefresh(context.Context, string) (Session, error)
	RevokeSession(context.Context, string, time.Time) error
	RevokeClient(context.Context, string, time.Time) error
	RevokeMemberApplication(context.Context, string, string, time.Time) error
	ListSessions(context.Context, string, time.Time) ([]Session, error)
	TouchSession(context.Context, string, time.Time) error
}

type ApplicationReader interface {
	Get(context.Context, string) (oidcclient.Client, error)
	List(context.Context) ([]oidcclient.Client, error)
}

type Identity struct {
	Subject, Email, Name     string
	Role                     actor.Role
	Apps                     []string
	ApplicationRoleOverrides map[string]string
}

type IdentityReader interface {
	ResolveOIDCIdentity(context.Context, string) (Identity, error)
}

type TokenPair struct {
	AccessToken  string
	IDToken      string
	RefreshToken string
	ExpiresIn    int64
	Scope        string
}

type Service struct {
	repository   Repository
	applications ApplicationReader
	identities   IdentityReader
	keys         *SigningKeyManager
	issuer       func() string
	now          func() time.Time
}

func NewService(
	repository Repository,
	applications ApplicationReader,
	identities IdentityReader,
	keys *SigningKeyManager,
) *Service {
	return &Service{
		repository: repository, applications: applications,
		identities: identities, keys: keys,
		now: func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) WithClock(clock func() time.Time) *Service {
	s.now = clock

	return s
}

func (s *Service) WithIssuer(issuer func() string) *Service {
	s.issuer = issuer

	return s
}

func AllowedScopes() []string {
	return []string{ScopeOpenID, ScopeProfile, ScopeEmail, ScopeApps, ScopeOffline}
}

func (s *Service) Issuer() string {
	if s.issuer == nil {
		return ""
	}

	return strings.TrimSuffix(strings.TrimSpace(s.issuer()), "/")
}

func (s *Service) JWKS(ctx context.Context) (map[string]any, error) {
	if s.keys == nil {
		return nil, ErrInvalidGrant
	}

	return s.keys.JWKS(ctx)
}

// Ready makes discovery fail closed while one of its runtime dependencies is
// unavailable. It never publishes an issuer based on configuration alone.
func (s *Service) Ready(ctx context.Context) error {
	if s.repository == nil || s.applications == nil || s.identities == nil || s.keys == nil {
		return ErrInvalidGrant
	}

	identityReadiness, ok := s.identities.(interface{ Ready(context.Context) error })
	if !ok {
		return ErrInvalidGrant
	}

	issuer := s.Issuer()
	if !strings.HasPrefix(issuer, "https://") {
		return ErrInvalidGrant
	}

	if _, err := s.applications.List(ctx); err != nil {
		return err
	}

	if err := identityReadiness.Ready(ctx); err != nil {
		return err
	}

	_, err := s.JWKS(ctx)

	return err
}

func (s *Service) RevokeClientSessions(ctx context.Context, clientKey string) error {
	return s.repository.RevokeClient(ctx, clientKey, s.now().UTC())
}

func (s *Service) RevokeApplication(
	ctx context.Context,
	email, clientKey string,
	at time.Time,
) error {
	normalizedEmail := strings.ToLower(email)

	identity, identityErr := s.identities.ResolveOIDCIdentity(ctx, normalizedEmail)
	if identityErr != nil || identity.Subject == "" {
		return ErrDenied
	}

	if _, eventErr := s.RecordApplicationAccessRevocation(ctx, clientKey, identity.Subject, at); eventErr != nil {
		return eventErr
	}

	return s.repository.RevokeMemberApplication(ctx, normalizedEmail, clientKey, at.UTC())
}

type SessionSummary struct {
	ID, ClientKey, Device string
	CreatedAt, LastUsedAt time.Time
}

func (s *Service) ListSessions(
	ctx context.Context,
	email string,
	now time.Time,
) ([]SessionSummary, error) {
	sessions, err := s.repository.ListSessions(ctx, strings.ToLower(email), now.UTC())
	if err != nil {
		return nil, err
	}

	result := make([]SessionSummary, 0, len(sessions))
	for _, session := range sessions {
		result = append(result, SessionSummary{
			ID: session.ID, ClientKey: session.ClientKey, Device: session.Device,
			CreatedAt: session.CreatedAt, LastUsedAt: session.LastUsedAt,
		})
	}

	return result, nil
}

func (s *Service) RevokeAccountSession(
	ctx context.Context,
	email, id string,
	now time.Time,
) error {
	session, err := s.repository.GetSession(ctx, id)
	if err != nil || !strings.EqualFold(session.Email, email) {
		return domain.ErrNotFound
	}

	return s.repository.RevokeSession(ctx, id, now.UTC())
}

func (s *Service) ValidateAuthorization(
	ctx context.Context,
	clientID, redirectURI, challenge, method, rawScopes string,
	person actor.Actor,
) (oidcclient.Client, []string, error) {
	client, err := s.client(ctx, clientID)
	if err != nil || !slices.Contains(client.RedirectURIs, redirectURI) ||
		!validS256(challenge, method) {
		return oidcclient.Client{}, nil, ErrInvalidClient
	}

	scopes, err := normalizeScopes(rawScopes)
	if err != nil {
		return oidcclient.Client{}, nil, err
	}

	if !oidcclient.CanAccess(person.Role, person.Apps, client.Key) {
		return oidcclient.Client{}, nil, ErrDenied
	}

	if oidcclient.ResolveRole(client, person.Role, person.ApplicationRoleOverrides).Role == "" {
		return oidcclient.Client{}, nil, ErrDenied
	}

	return client, scopes, nil
}

func (s *Service) Authorize(
	ctx context.Context,
	clientID, redirectURI, challenge, nonce string,
	person actor.Actor,
	scopes []string,
	device string,
) (string, error) {
	client, err := s.client(ctx, clientID)

	normalizedScopes, scopeErr := normalizeScopes(strings.Join(scopes, " "))
	if err != nil || !slices.Contains(client.RedirectURIs, redirectURI) ||
		!validS256(challenge, "S256") || nonce == "" ||
		len(nonce) > 1024 || scopeErr != nil {
		return "", ErrInvalidClient
	}

	if !oidcclient.CanAccess(person.Role, person.Apps, client.Key) ||
		oidcclient.ResolveRole(client, person.Role, person.ApplicationRoleOverrides).Role == "" {
		return "", ErrDenied
	}

	scopes = normalizedScopes

	identity := Identity{
		Subject: person.MemberID, Email: strings.ToLower(person.Email),
		Name: person.Name, Role: person.Role, Apps: append([]string(nil), person.Apps...),
	}
	if person.Role == actor.RoleOwner {
		identity.Subject = "owner:" + identity.Email
	}

	if identity.Subject == "" || identity.Email == "" {
		return "", ErrDenied
	}

	code, err := randomOpaqueToken()
	if err != nil {
		return "", err
	}

	now := s.now().UTC()

	err = s.repository.CreateCode(ctx, AuthorizationCode{
		Hash: hashToken(code), ClientKey: client.Key, RedirectURI: redirectURI,
		Challenge: challenge, Nonce: nonce, Subject: identity.Subject,
		Email: identity.Email, Name: identity.Name, Device: device, Apps: identity.Apps,
		Scopes: append([]string(nil), scopes...), CreatedAt: now, ExpiresAt: now.Add(AuthorizationTTL),
	})
	if err != nil {
		return "", err
	}

	return code, nil
}

func (s *Service) ExchangeCode(
	ctx context.Context,
	code, clientID, redirectURI, verifier string,
) (TokenPair, error) {
	client, err := s.client(ctx, clientID)
	if err != nil || code == "" || verifier == "" {
		return TokenPair{}, ErrInvalidGrant
	}

	authorization, err := s.repository.ConsumeCode(ctx, hashToken(code), s.now().UTC())
	if err != nil || authorization.ClientKey != client.Key ||
		authorization.RedirectURI != redirectURI || !verifyS256(authorization.Challenge, verifier) {
		return TokenPair{}, ErrInvalidGrant
	}

	identity, err := s.identities.ResolveOIDCIdentity(ctx, authorization.Email)
	if err != nil || identity.Subject != authorization.Subject ||
		!oidcclient.CanAccess(identity.Role, identity.Apps, client.Key) {
		return TokenPair{}, ErrDenied
	}

	resolvedRole := oidcclient.ResolveRole(client, identity.Role, identity.ApplicationRoleOverrides)
	if resolvedRole.Role == "" {
		return TokenPair{}, ErrDenied
	}

	refreshToken := ""
	refreshHash := ""
	expires := s.now().UTC().Add(accessTokenLifetime)

	if slices.Contains(authorization.Scopes, ScopeOffline) {
		refreshToken, err = randomOpaqueToken()
		if err != nil {
			return TokenPair{}, err
		}

		refreshHash = hashToken(refreshToken)
		expires = s.now().UTC().Add(RefreshTTL)
	}

	session := Session{
		ID: uuid.NewV7().String(), ClientKey: client.Key, Subject: identity.Subject,
		Email: identity.Email, Name: identity.Name, Apps: append([]string(nil), identity.Apps...),
		Device:    authorization.Device,
		Scopes:    append([]string(nil), authorization.Scopes...),
		CreatedAt: s.now().UTC(), ExpiresAt: expires, LastUsedAt: s.now().UTC(),
	}
	if err = s.repository.CreateSession(ctx, session, refreshHash); err != nil {
		return TokenPair{}, err
	}

	return s.tokens(ctx, client, session, authorization.Nonce, refreshToken, resolvedRole.Role)
}

func (s *Service) Refresh(
	ctx context.Context,
	rawRefreshToken, clientID string,
) (TokenPair, error) {
	client, err := s.client(ctx, clientID)
	if err != nil {
		return TokenPair{}, ErrInvalidGrant
	}

	oldHash := hashToken(rawRefreshToken)

	oldSession, err := s.repository.FindRefresh(ctx, oldHash)
	if err != nil || oldSession.ClientKey != client.Key ||
		!slices.Contains(oldSession.Scopes, ScopeOffline) {
		return TokenPair{}, ErrInvalidGrant
	}

	identity, err := s.identities.ResolveOIDCIdentity(ctx, oldSession.Email)
	if err != nil || identity.Subject != oldSession.Subject ||
		!oidcclient.CanAccess(identity.Role, identity.Apps, client.Key) {
		_ = s.repository.RevokeSession(ctx, oldSession.ID, s.now().UTC())

		return TokenPair{}, ErrDenied
	}

	resolvedRole := oidcclient.ResolveRole(client, identity.Role, identity.ApplicationRoleOverrides)
	if resolvedRole.Role == "" {
		_ = s.repository.RevokeSession(ctx, oldSession.ID, s.now().UTC())

		return TokenPair{}, ErrDenied
	}

	newToken, err := randomOpaqueToken()
	if err != nil {
		return TokenPair{}, err
	}

	session, err := s.repository.RotateRefresh(
		ctx, oldHash, hashToken(newToken), s.now().UTC(),
	)
	if err != nil {
		return TokenPair{}, err
	}

	current, err := s.repository.GetSession(ctx, session.ID)
	if err != nil || current.RevokedAt != nil {
		return TokenPair{}, ErrRefreshReuse
	}

	session.Apps, session.Name, session.Email = identity.Apps, identity.Name, identity.Email
	session.LastUsedAt = s.now().UTC()

	return s.tokens(ctx, client, session, "", newToken, resolvedRole.Role)
}

//nolint:tagliatelle // OIDC and JWT claim names are defined by their protocol.
type Claims struct {
	Issuer        string   `json:"iss"`
	Subject       string   `json:"sub"`
	Audience      string   `json:"aud"`
	ExpiresAt     int64    `json:"exp"`
	IssuedAt      int64    `json:"iat"`
	TokenID       string   `json:"jti"`
	SessionID     string   `json:"sid"`
	Scope         string   `json:"scope"`
	TokenUse      string   `json:"token_use,omitempty"`
	Apps          []string `json:"apps,omitempty"`
	Roles         []string `json:"roles,omitempty"`
	Nonce         string   `json:"nonce,omitempty"`
	Name          string   `json:"name,omitempty"`
	Email         string   `json:"email,omitempty"`
	EmailVerified bool     `json:"email_verified,omitempty"`
	AccountEmail  string   `json:"-"`
}

func (s *Service) tokens(
	ctx context.Context,
	client oidcclient.Client,
	session Session,
	nonce, refresh string,
	role string,
) (TokenPair, error) {
	if s.keys == nil {
		return TokenPair{}, ErrInvalidGrant
	}

	issuer := ""
	if s.issuer != nil {
		issuer = strings.TrimSuffix(strings.TrimSpace(s.issuer()), "/")
	}

	if !strings.HasPrefix(issuer, "https://") {
		return TokenPair{}, ErrInvalidGrant
	}

	now := s.now().UTC()
	expires := now.Add(accessTokenLifetime)
	scope := strings.Join(session.Scopes, " ")

	claims := Claims{
		Issuer:  issuer,
		Subject: session.Subject, Audience: client.Key,
		ExpiresAt: expires.Unix(), IssuedAt: now.Unix(),
		TokenID: uuid.NewV7().String(), SessionID: session.ID, Scope: scope,
		TokenUse: AccessTokenUse, Roles: []string{role},
	}
	if slices.Contains(session.Scopes, ScopeApps) {
		claims.Apps = append([]string(nil), session.Apps...)
	}

	access, err := s.keys.Sign(ctx, claims)
	if err != nil {
		return TokenPair{}, err
	}

	idClaims := claims
	idClaims.Audience, idClaims.Nonce = client.Key, nonce
	idClaims.TokenUse = IDTokenUse

	idClaims.TokenID = uuid.NewV7().String()
	if !slices.Contains(session.Scopes, ScopeProfile) {
		idClaims.Name = ""
	} else {
		idClaims.Name = session.Name
	}

	if !slices.Contains(session.Scopes, ScopeEmail) {
		idClaims.Email = ""
	} else {
		idClaims.Email = session.Email
		idClaims.EmailVerified = true
	}

	idToken, err := s.keys.Sign(ctx, idClaims)
	if err != nil {
		return TokenPair{}, err
	}

	return TokenPair{
		AccessToken: access, IDToken: idToken, RefreshToken: refresh,
		ExpiresIn: int64(accessTokenLifetime.Seconds()), Scope: scope,
	}, nil
}

func (s *Service) client(ctx context.Context, clientID string) (oidcclient.Client, error) {
	if s.applications == nil || !strings.HasPrefix(clientID, "app:") {
		return oidcclient.Client{}, ErrInvalidClient
	}

	client, err := s.applications.Get(ctx, strings.TrimPrefix(clientID, "app:"))
	if err != nil || client.ArchivedAt != nil || client.ID != clientID {
		return oidcclient.Client{}, ErrInvalidClient
	}

	return client, nil
}

func normalizeScopes(raw string) ([]string, error) {
	fields := strings.Fields(raw)
	if !slices.Contains(fields, ScopeOpenID) {
		return nil, errors.New("openid scope is required")
	}

	allowed := map[string]bool{}
	for _, scope := range AllowedScopes() {
		allowed[scope] = true
	}

	seen := map[string]bool{}

	out := make([]string, 0, len(fields))
	for _, scope := range fields {
		if !allowed[scope] || seen[scope] {
			return nil, errors.New("invalid OIDC scope")
		}

		seen[scope] = true
		out = append(out, scope)
	}

	slices.Sort(out)

	return out, nil
}

func validS256(challenge, method string) bool {
	if method != "S256" || len(challenge) != 43 {
		return false
	}

	decoded, err := base64.RawURLEncoding.DecodeString(challenge)

	return err == nil && len(decoded) == sha256.Size
}

func verifyS256(challenge, verifier string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}

	for _, character := range verifier {
		if (character < 'A' || character > 'Z') &&
			(character < 'a' || character > 'z') &&
			(character < '0' || character > '9') &&
			!strings.ContainsRune("-._~", character) {
			return false
		}
	}

	sum := sha256.Sum256([]byte(verifier))
	expected := base64.RawURLEncoding.EncodeToString(sum[:])

	return subtle.ConstantTimeCompare([]byte(expected), []byte(challenge)) == 1
}

func randomOpaqueToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(value), nil
}

func hashToken(value string) string {
	sum := sha256.Sum256([]byte(value))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Service) UserInfo(ctx context.Context, token string, issuer string) (map[string]any, error) {
	// The unverified audience only selects the expected audience below. The
	// signature, issuer, expiration, and same audience are then validated before
	// any session or client data is trusted.
	var unverified Claims
	if err := jwt.ParseInsecure(token, &unverified); err != nil || unverified.Audience == "" {
		return nil, ErrInvalidGrant
	}

	var claims Claims

	err := jwt.Parse(
		ctx, token, &claims, s.keys,
		jwt.WithAllowedAlgorithms(OIDCSigningAlgorithm),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(unverified.Audience),
		jwt.WithRequiredClaims("exp", "sub", "aud", "sid"),
		jwt.WithClock(s.now),
	)
	if err != nil {
		return nil, ErrInvalidGrant
	}

	session, err := s.repository.GetSession(ctx, claims.SessionID)
	if err != nil || session.RevokedAt != nil ||
		!session.ExpiresAt.After(s.now().UTC()) ||
		session.ClientKey != claims.Audience || session.Subject != claims.Subject ||
		claims.TokenUse != AccessTokenUse {
		return nil, ErrInvalidGrant
	}

	client, err := s.client(ctx, "app:"+session.ClientKey)
	if err != nil {
		return nil, ErrInvalidGrant
	}

	identity, err := s.identities.ResolveOIDCIdentity(ctx, session.Email)
	if err != nil || identity.Subject != session.Subject ||
		!oidcclient.CanAccess(identity.Role, identity.Apps, client.Key) {
		return nil, ErrDenied
	}

	resolvedRole := oidcclient.ResolveRole(client, identity.Role, identity.ApplicationRoleOverrides)
	if resolvedRole.Role == "" {
		return nil, ErrDenied
	}

	if err = s.repository.TouchSession(ctx, session.ID, s.now().UTC()); err != nil {
		return nil, err
	}

	result := map[string]any{"sub": claims.Subject}

	result["roles"] = []string{resolvedRole.Role}
	if slices.Contains(session.Scopes, ScopeProfile) && identity.Name != "" {
		result["name"] = identity.Name
	}

	if slices.Contains(session.Scopes, ScopeEmail) {
		result["email"] = identity.Email
		result["email_verified"] = true
	}

	if slices.Contains(session.Scopes, ScopeApps) {
		result["apps"] = identity.Apps
	}

	return result, nil
}

// ValidateAccessToken validates an active user access token for the exact
// registered application audience. It deliberately does not accept ID tokens,
// MCP tokens, client credentials, or a caller-selected subject.
func (s *Service) ValidateAccessToken(
	ctx context.Context,
	token, issuer, expectedAudience string,
) (Claims, error) {
	if expectedAudience == "" || s.keys == nil || s.repository == nil ||
		s.applications == nil || s.identities == nil {
		return Claims{}, ErrInvalidGrant
	}

	var claims Claims

	err := jwt.Parse(
		ctx, token, &claims, s.keys,
		jwt.WithAllowedAlgorithms(OIDCSigningAlgorithm),
		jwt.WithIssuer(strings.TrimSuffix(issuer, "/")),
		jwt.WithAudience(expectedAudience),
		jwt.WithRequiredClaims("exp", "iat", "jti", "sub", "aud", "sid", "token_use"),
		jwt.WithClock(s.now),
	)
	if err != nil || claims.TokenUse != AccessTokenUse || claims.Subject == "" ||
		claims.SessionID == "" || claims.TokenID == "" || claims.IssuedAt <= 0 ||
		claims.ExpiresAt <= claims.IssuedAt {
		return Claims{}, ErrInvalidGrant
	}

	session, err := s.repository.GetSession(ctx, claims.SessionID)
	if err != nil || session.RevokedAt != nil ||
		!session.ExpiresAt.After(s.now().UTC()) ||
		session.ClientKey != expectedAudience || session.Subject != claims.Subject ||
		!slices.Contains(session.Scopes, ScopeOpenID) {
		return Claims{}, ErrInvalidGrant
	}

	claims.AccountEmail = strings.ToLower(session.Email)

	client, err := s.client(ctx, "app:"+expectedAudience)
	if err != nil {
		return Claims{}, ErrInvalidGrant
	}

	identity, err := s.identities.ResolveOIDCIdentity(ctx, session.Email)

	resolvedRole := oidcclient.ResolveRole(client, identity.Role, identity.ApplicationRoleOverrides)
	if err != nil || identity.Subject != claims.Subject ||
		!oidcclient.CanAccess(identity.Role, identity.Apps, client.Key) ||
		resolvedRole.Role == "" ||
		!slices.Equal(claims.Roles, []string{resolvedRole.Role}) {
		return Claims{}, ErrDenied
	}

	return claims, nil
}

// ValidateApplicationAccessToken uses the unverified audience only to select
// the expected value for ValidateAccessToken, which then verifies that exact
// audience with Girdra's EdDSA keys before trusting any claim.
func (s *Service) ValidateApplicationAccessToken(
	ctx context.Context,
	token, issuer string,
) (Claims, error) {
	var unverified Claims
	if err := jwt.ParseInsecure(token, &unverified); err != nil || unverified.Audience == "" {
		return Claims{}, ErrInvalidGrant
	}

	return s.ValidateAccessToken(ctx, token, issuer, unverified.Audience)
}

// ValidateCredentialGrantSession rechecks the OIDC authorization at the time
// the user approves a pending grant, without retaining or replaying the bearer
// access token in the consent transaction.
func (s *Service) ValidateCredentialGrantSession(
	ctx context.Context,
	sessionID, subject, clientKey string,
) error {
	if sessionID == "" || subject == "" || clientKey == "" ||
		s.repository == nil || s.applications == nil || s.identities == nil {
		return ErrInvalidGrant
	}

	session, err := s.repository.GetSession(ctx, sessionID)
	if err != nil || session.RevokedAt != nil ||
		!session.ExpiresAt.After(s.now().UTC()) ||
		session.ClientKey != clientKey || session.Subject != subject {
		return ErrInvalidGrant
	}

	client, err := s.client(ctx, "app:"+clientKey)
	if err != nil {
		return ErrInvalidGrant
	}

	identity, err := s.identities.ResolveOIDCIdentity(ctx, session.Email)
	if err != nil || identity.Subject != subject ||
		!oidcclient.CanAccess(identity.Role, identity.Apps, client.Key) ||
		oidcclient.ResolveRole(client, identity.Role, identity.ApplicationRoleOverrides).Role == "" {
		return ErrDenied
	}

	return nil
}

// VerifyGrantCapability authenticates the narrow reconciliation capability.
// The grant's persisted status is intentionally not consulted: a still-live
// signed grant must be usable to learn that it was revoked. Its audience
// bounds every subsequent repository query to one registered application.
func (s *Service) VerifyGrantCapability(
	ctx context.Context,
	token, issuer string,
) (clientKey, subject, grantID string, err error) {
	if s.keys == nil || token == "" || issuer != s.Issuer() {
		return "", "", "", ErrInvalidGrant
	}

	var unverified Claims
	if err = jwt.ParseInsecure(token, &unverified); err != nil ||
		unverified.Audience == "" {
		return "", "", "", ErrInvalidGrant
	}

	var claims grantCapabilityClaims

	err = jwt.Parse(
		ctx, token, &claims, s.keys,
		jwt.WithAllowedAlgorithms(OIDCSigningAlgorithm),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(unverified.Audience),
		jwt.WithRequiredClaims("exp", "sub", "aud", "jti"),
		jwt.WithClock(s.now),
	)
	if err != nil || claims.Subject == "" || claims.TokenID == "" ||
		claims.TokenUse != GrantUse {
		return "", "", "", ErrInvalidGrant
	}

	client, clientErr := s.client(ctx, "app:"+claims.Audience)
	if clientErr != nil || client.Key != claims.Audience {
		return "", "", "", ErrInvalidGrant
	}

	return client.Key, claims.Subject, claims.TokenID, nil
}

//nolint:tagliatelle // JWT claim names are protocol-defined.
type grantCapabilityClaims struct {
	Issuer    string `json:"iss"`
	Subject   string `json:"sub"`
	Audience  string `json:"aud"`
	ExpiresAt int64  `json:"exp"`
	TokenID   string `json:"jti"`
	TokenUse  string `json:"token_use"`
}

func (s *Service) Revoke(ctx context.Context, token, clientID string) error {
	if token == "" {
		return nil
	}

	if session, err := s.repository.FindRefresh(ctx, hashToken(token)); err == nil {
		client, clientErr := s.client(ctx, clientID)
		if clientErr != nil || session.ClientKey != client.Key {
			return nil
		}

		return s.repository.RevokeSession(ctx, session.ID, s.now().UTC())
	}

	if s.keys == nil {
		return nil
	}

	var claims Claims
	// Use the untrusted audience only as the expected value for the subsequent
	// signature-verifying parse; it never grants access by itself.
	var unverified Claims
	if err := jwt.ParseInsecure(token, &unverified); err != nil || unverified.Audience == "" {
		return nil
	}

	issuer := ""
	if s.issuer != nil {
		issuer = strings.TrimSuffix(strings.TrimSpace(s.issuer()), "/")
	}

	err := jwt.Parse(
		ctx, token, &claims, s.keys,
		jwt.WithAllowedAlgorithms(OIDCSigningAlgorithm),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(unverified.Audience),
		jwt.WithRequiredClaims("exp", "sub", "aud", "sid"),
		jwt.WithClock(s.now),
	)
	if err != nil || claims.TokenUse != AccessTokenUse {
		return nil
	}

	client, clientErr := s.client(ctx, clientID)
	if clientErr != nil || claims.Audience != client.Key {
		return nil
	}

	return s.repository.RevokeSession(ctx, claims.SessionID, s.now().UTC())
}
