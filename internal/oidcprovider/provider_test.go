package oidcprovider_test

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/NyeKo-ItL/jwt"
	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/oidcclient"
	"go.girdra.dev/girdra/internal/oidcprovider"
)

type memoryProviderRepository struct {
	mu          sync.Mutex
	codes       map[string]oidcprovider.AuthorizationCode
	sessions    map[string]oidcprovider.Session
	refresh     map[string]memoryRefreshToken
	revocations []oidcprovider.Revocation
	sequence    int64
}

type memoryRefreshToken struct {
	sessionID string
	expiresAt time.Time
	consumed  bool
	revoked   bool
}

func newMemoryProviderRepository() *memoryProviderRepository {
	return &memoryProviderRepository{
		codes:    map[string]oidcprovider.AuthorizationCode{},
		sessions: map[string]oidcprovider.Session{},
		refresh:  map[string]memoryRefreshToken{},
	}
}

func (r *memoryProviderRepository) CreateCode(_ context.Context, value oidcprovider.AuthorizationCode) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.codes[value.Hash]; exists {
		return errors.New("duplicate code")
	}

	r.codes[value.Hash] = value

	return nil
}

func (r *memoryProviderRepository) ConsumeCode(
	_ context.Context,
	hash string,
	now time.Time,
) (oidcprovider.AuthorizationCode, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, exists := r.codes[hash]
	if !exists || value.Hash == "" || !value.ExpiresAt.After(now) {
		return oidcprovider.AuthorizationCode{}, oidcprovider.ErrInvalidGrant
	}

	delete(r.codes, hash)

	return value, nil
}

func (r *memoryProviderRepository) CreateSession(
	_ context.Context,
	value oidcprovider.Session,
	refreshHash string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.sessions[value.ID] = value
	if refreshHash != "" {
		r.refresh[refreshHash] = memoryRefreshToken{sessionID: value.ID, expiresAt: value.ExpiresAt}
	}

	return nil
}

func (r *memoryProviderRepository) GetSession(_ context.Context, id string) (oidcprovider.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, exists := r.sessions[id]
	if !exists {
		return oidcprovider.Session{}, oidcprovider.ErrInvalidGrant
	}

	return value, nil
}

func (r *memoryProviderRepository) FindRefresh(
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

func (r *memoryProviderRepository) RotateRefresh(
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
	r.sessions[old.sessionID] = value
	r.refresh[nextHash] = memoryRefreshToken{sessionID: value.ID, expiresAt: value.ExpiresAt}

	return value, nil
}

func (r *memoryProviderRepository) RevokeSession(_ context.Context, id string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, exists := r.sessions[id]
	if exists && value.RevokedAt == nil {
		value.RevokedAt = &now
		r.sessions[id] = value
		r.revokeFamilyLocked(id)
	}

	return nil
}

func (r *memoryProviderRepository) RevokeClient(_ context.Context, client string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for id, value := range r.sessions {
		if value.ClientKey == client && value.RevokedAt == nil {
			value.RevokedAt = &now
			r.sessions[id] = value
			r.revokeFamilyLocked(id)
		}
	}

	return nil
}

func (r *memoryProviderRepository) RevokeMemberApplication(
	ctx context.Context,
	email, client string,
	now time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for id, value := range r.sessions {
		if value.Email == email && value.ClientKey == client && value.RevokedAt == nil {
			value.RevokedAt = &now
			r.sessions[id] = value
			r.revokeFamilyLocked(id)
		}
	}

	return nil
}

func (r *memoryProviderRepository) AppendRevocation(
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

func (r *memoryProviderRepository) ListRevocations(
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

func (r *memoryProviderRepository) AcknowledgeRevocation(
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

func (r *memoryProviderRepository) revokeFamilyLocked(id string) {
	for hash, token := range r.refresh {
		if token.sessionID == id {
			token.revoked = true
			r.refresh[hash] = token
		}
	}
}

func (r *memoryProviderRepository) ListSessions(
	_ context.Context,
	email string,
	now time.Time,
) ([]oidcprovider.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([]oidcprovider.Session, 0)

	for _, value := range r.sessions {
		if value.Email == email && value.RevokedAt == nil && value.ExpiresAt.After(now) {
			result = append(result, value)
		}
	}

	return result, nil
}

func (r *memoryProviderRepository) TouchSession(
	_ context.Context,
	id string,
	now time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, exists := r.sessions[id]
	if exists && value.RevokedAt == nil {
		value.LastUsedAt = now
		r.sessions[id] = value
	}

	return nil
}

type memoryApplicationReader struct{ value oidcclient.Client }

func (r memoryApplicationReader) Get(_ context.Context, key string) (oidcclient.Client, error) {
	if key != r.value.Key {
		return oidcclient.Client{}, oidcclient.ErrNotFound
	}

	return r.value, nil
}

func (r memoryApplicationReader) List(context.Context) ([]oidcclient.Client, error) {
	return []oidcclient.Client{r.value}, nil
}

type memoryIdentities struct {
	value oidcprovider.Identity
	err   error
}

func (r *memoryIdentities) ResolveOIDCIdentity(context.Context, string) (oidcprovider.Identity, error) {
	return r.value, r.err
}

type memoryKeyStore struct {
	state oidcprovider.SigningKeyState
}

func (s *memoryKeyStore) Current(
	_ context.Context,
	now time.Time,
) (oidcprovider.SigningKeyState, []oidcprovider.SigningKey, error) {
	if s.state.CurrentID == "" {
		seed := sha256.Sum256([]byte("oidc test signing key"))
		private := ed25519.NewKeyFromSeed(seed[:])
		s.state = oidcprovider.SigningKeyState{CurrentID: "kid-1", RotateAt: now.Add(time.Hour)}

		return s.state, []oidcprovider.SigningKey{{ID: s.state.CurrentID, Private: private}}, nil
	}

	seed := sha256.Sum256([]byte("oidc test signing key"))
	private := ed25519.NewKeyFromSeed(seed[:])

	return s.state, []oidcprovider.SigningKey{{ID: s.state.CurrentID, Private: private}}, nil
}

func TestAuthorizationCodePKCEClaimsUserInfoAndRefreshReuse(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	repository := newMemoryProviderRepository()
	client := oidcclient.Client{
		ID: "app:chores", Key: "chores", Name: "Chores",
		RedirectURIs:     []string{"https://chores.example/callback"},
		ApplicationRoles: []string{"contributor", "administrator"},
		RoleMappings:     map[string]string{"member": "contributor"},
	}
	identity := &memoryIdentities{value: oidcprovider.Identity{
		Subject: "member-01", Email: "member@example.test", Name: "Member",
		Role: actor.RoleMember, Apps: []string{"chores"},
	}}
	keys := oidcprovider.NewSigningKeyManager(&memoryKeyStore{}).WithClock(func() time.Time { return now })
	service := oidcprovider.NewService(
		repository, memoryApplicationReader{value: client}, identity, keys,
	).WithClock(func() time.Time { return now }).WithIssuer(func() string { return "https://girdra.example" })

	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])
	person := actor.Actor{
		Email: identity.value.Email, MemberID: identity.value.Subject,
		Role: identity.value.Role, Apps: identity.value.Apps,
	}
	scopes := []string{
		oidcprovider.ScopeOpenID, oidcprovider.ScopeProfile, oidcprovider.ScopeEmail,
		oidcprovider.ScopeApps, oidcprovider.ScopeOffline,
	}
	expectedScopeClaim := "apps email offline_access openid profile"

	code, err := service.Authorize(
		context.Background(), client.ID, client.RedirectURIs[0], challenge,
		"nonce-123", person, scopes, "browser",
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.ExchangeCode(
		context.Background(), code, client.ID, client.RedirectURIs[0], "wrong-verifier",
	); !errors.Is(err, oidcprovider.ErrInvalidGrant) {
		t.Fatalf("wrong verifier error = %v", err)
	}
	// Authorization codes are consumed even on a failed verifier attempt.
	if _, err = service.ExchangeCode(
		context.Background(), code, client.ID, client.RedirectURIs[0], verifier,
	); !errors.Is(err, oidcprovider.ErrInvalidGrant) {
		t.Fatalf("replayed code error = %v", err)
	}

	code, err = service.Authorize(
		context.Background(), client.ID, client.RedirectURIs[0], challenge,
		"nonce-456", person, scopes, "browser",
	)
	if err != nil {
		t.Fatal(err)
	}

	pair, err := service.ExchangeCode(
		context.Background(), code, client.ID, client.RedirectURIs[0], verifier,
	)
	if err != nil {
		t.Fatal(err)
	}

	if pair.RefreshToken == "" || pair.ExpiresIn != 900 || pair.Scope == "" {
		t.Fatalf("token response = %#v", pair)
	}

	session, err := repository.FindRefresh(context.Background(), hashTokenForTest(pair.RefreshToken))
	if err != nil || session.ExpiresAt.Sub(now) != oidcprovider.RefreshTTL {
		t.Fatalf("offline session expiry = %v err=%v", session.ExpiresAt.Sub(now), err)
	}

	publicKeys, err := keys.PublicKeys(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	assertAuthorizationTokenClaims(
		t, pair, publicKeys[0], service, now, client.Key, identity.value.Subject,
		identity.value.Email, "nonce-456", expectedScopeClaim, "contributor",
	)

	identity.value.ApplicationRoleOverrides = map[string]string{"chores": "administrator"}

	next, err := service.Refresh(context.Background(), pair.RefreshToken, client.ID)
	if err != nil || next.RefreshToken == "" || next.RefreshToken == pair.RefreshToken {
		t.Fatalf("rotated refresh = %#v, error %v", next, err)
	}

	var refreshedClaims oidcprovider.Claims
	if err = jwt.Parse(
		context.Background(), next.AccessToken, &refreshedClaims, jwt.StaticKeyProvider(publicKeys[0]),
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm),
		jwt.WithIssuer("https://girdra.example"), jwt.WithAudience(client.Key),
		jwt.WithClock(func() time.Time { return now }),
	); err != nil || len(refreshedClaims.Roles) != 1 || refreshedClaims.Roles[0] != "administrator" {
		t.Fatalf("refresh role claim = %#v, error %v", refreshedClaims.Roles, err)
	}

	refreshedUserInfo, err := service.UserInfo(context.Background(), next.AccessToken, "https://girdra.example")

	refreshedRoles, rolesOK := refreshedUserInfo["roles"].([]string)
	if err != nil || !rolesOK || len(refreshedRoles) != 1 || refreshedRoles[0] != "administrator" {
		t.Fatalf("refreshed userinfo role = %#v, error %v", refreshedUserInfo["roles"], err)
	}

	if _, err = service.Refresh(
		context.Background(),
		pair.RefreshToken,
		client.ID,
	); !errors.Is(
		err,
		oidcprovider.ErrRefreshReuse,
	) {
		t.Fatalf("refresh reuse error = %v", err)
	}

	if _, err = service.UserInfo(
		context.Background(),
		pair.AccessToken,
		"https://girdra.example",
	); !errors.Is(
		err,
		oidcprovider.ErrInvalidGrant,
	) {
		t.Fatalf("userinfo accepted an access token after refresh-family reuse: %v", err)
	}

	wrongAudience, err := keys.Sign(context.Background(), oidcprovider.Claims{
		Issuer: "https://girdra.example", Subject: identity.value.Subject,
		Audience: "another-app", ExpiresAt: now.Add(time.Minute).Unix(),
		IssuedAt: now.Unix(), TokenID: "different-aud",
		SessionID: session.ID, TokenUse: oidcprovider.AccessTokenUse,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.UserInfo(
		context.Background(),
		wrongAudience,
		"https://girdra.example",
	); !errors.Is(
		err,
		oidcprovider.ErrInvalidGrant,
	) {
		t.Fatalf("userinfo accepted a token with another application audience: %v", err)
	}
}

func assertAuthorizationTokenClaims(
	t *testing.T,
	pair oidcprovider.TokenPair,
	signingKey jwt.Key,
	service *oidcprovider.Service,
	now time.Time,
	clientKey, subject, email, nonce, expectedScope, role string,
) {
	t.Helper()

	var idClaims oidcprovider.Claims
	if err := jwt.Parse(
		context.Background(), pair.IDToken, &idClaims, jwt.StaticKeyProvider(signingKey),
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm),
		jwt.WithIssuer("https://girdra.example"),
		jwt.WithAudience(clientKey),
		jwt.WithClock(func() time.Time { return now }),
	); err != nil {
		t.Fatalf("ID token parse: %v", err)
	}

	if idClaims.Subject != subject || idClaims.Audience != clientKey ||
		idClaims.Nonce != nonce || idClaims.TokenUse != oidcprovider.IDTokenUse ||
		idClaims.Scope != expectedScope || len(idClaims.Apps) != 1 || idClaims.Apps[0] != clientKey ||
		len(idClaims.Roles) != 1 || idClaims.Roles[0] != role {
		t.Fatalf("ID token claims = %#v", idClaims)
	}

	var accessClaims oidcprovider.Claims
	if err := jwt.Parse(
		context.Background(), pair.AccessToken, &accessClaims, jwt.StaticKeyProvider(signingKey),
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm),
		jwt.WithIssuer("https://girdra.example"),
		jwt.WithAudience(clientKey),
		jwt.WithClock(func() time.Time { return now }),
	); err != nil {
		t.Fatalf("access token parse: %v", err)
	}

	if accessClaims.Subject != subject || accessClaims.Audience != clientKey ||
		accessClaims.Scope != expectedScope || len(accessClaims.Apps) != 1 ||
		accessClaims.Apps[0] != clientKey || len(accessClaims.Roles) != 1 ||
		accessClaims.Roles[0] != role {
		t.Fatalf("access token claims = %#v", accessClaims)
	}

	userInfo, err := service.UserInfo(context.Background(), pair.AccessToken, "https://girdra.example")
	if err != nil || userInfo["sub"] != subject || userInfo["email"] != email {
		t.Fatalf("userinfo = %#v, error %v", userInfo, err)
	}

	validated, err := service.ValidateAccessToken(
		context.Background(), pair.AccessToken, "https://girdra.example", clientKey,
	)
	if err != nil || validated.Subject != subject || validated.Audience != clientKey ||
		validated.TokenUse != oidcprovider.AccessTokenUse {
		t.Fatalf("credential-grant token validation = %#v, error %v", validated, err)
	}

	if _, err = service.ValidateAccessToken(
		context.Background(), pair.AccessToken, "https://girdra.example", "another-app",
	); !errors.Is(err, oidcprovider.ErrInvalidGrant) {
		t.Fatalf("credential-grant token accepted for another audience: %v", err)
	}

	if apps, ok := userInfo["apps"].([]string); !ok || len(apps) != 1 || apps[0] != clientKey {
		t.Fatalf("userinfo apps claim = %#v", userInfo["apps"])
	}

	if roles, ok := userInfo["roles"].([]string); !ok || len(roles) != 1 || roles[0] != role {
		t.Fatalf("userinfo roles claim = %#v", userInfo["roles"])
	}
}

func hashTokenForTest(value string) string {
	sum := sha256.Sum256([]byte(value))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestApplicationAccessIsDefaultDenyForAuthorizeRefreshAndUserInfo(t *testing.T) {
	now := time.Now().UTC()
	repository := newMemoryProviderRepository()
	client := oidcclient.Client{
		ID: "app:chores", Key: "chores", RedirectURIs: []string{"https://chores.test/cb"},
	}
	identity := &memoryIdentities{value: oidcprovider.Identity{
		Subject: "member-1", Email: "member@example.test", Role: actor.RoleMember,
	}}
	keys := oidcprovider.NewSigningKeyManager(&memoryKeyStore{}).WithClock(func() time.Time { return now })
	service := oidcprovider.NewService(
		repository, memoryApplicationReader{value: client}, identity, keys,
	).WithClock(func() time.Time { return now }).WithIssuer(func() string { return "https://girdra.example" })
	person := actor.Actor{Email: identity.value.Email, MemberID: "member-1", Role: actor.RoleMember}
	digest := sha256.Sum256([]byte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])

	if _, _, err := service.ValidateAuthorization(
		context.Background(), client.ID, client.RedirectURIs[0], challenge, "S256",
		"openid", person,
	); !errors.Is(err, oidcprovider.ErrDenied) {
		t.Fatalf("unauthorized member was not denied: %v", err)
	}
}

func TestCredentialRevocationSignedReplayAckAndApplicationIsolation(t *testing.T) {
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	repository := newMemoryProviderRepository()
	client := oidcclient.Client{ID: "app:chores", Key: "chores"}
	keys := oidcprovider.NewSigningKeyManager(&memoryKeyStore{}).
		WithClock(func() time.Time { return now })
	service := oidcprovider.NewService(
		repository, memoryApplicationReader{value: client},
		&memoryIdentities{}, keys,
	).WithClock(func() time.Time { return now }).
		WithIssuer(func() string { return "https://girdra.example" })

	first, err := service.RevokeCredential(context.Background(), "chores", "member-1", "grant-a")
	if err != nil {
		t.Fatal(err)
	}

	retry, err := service.RevokeCredential(context.Background(), "chores", "member-1", "grant-a")
	if err != nil || retry.EventID != first.EventID || retry.Sequence != first.Sequence {
		t.Fatalf("retry event = %+v, error=%v; want same persisted event %+v", retry, err, first)
	}

	second, err := service.RevokeCredential(context.Background(), "chores", "member-1", "grant-b")
	if err != nil || second.Sequence <= first.Sequence {
		t.Fatalf("second revocation = %+v, error=%v; sequence must increase", second, err)
	}

	page, err := service.Revocations(context.Background(), "chores", "member-1", 0, 1)
	if err != nil || len(page.Events) != 1 || !page.HasMore {
		t.Fatalf("first page = %+v, error=%v", page, err)
	}

	if page.Events[0].SigningKeyID == "" || page.Events[0].JWS == "" {
		t.Fatalf("event was not signed with a key ID: %+v", page.Events[0])
	}

	nextPage, err := service.Revocations(
		context.Background(), "chores", "member-1", page.NextCursor, 1,
	)
	if err != nil || len(nextPage.Events) != 1 ||
		nextPage.Events[0].EventID != second.EventID ||
		nextPage.Events[0].Sequence <= page.Events[0].Sequence {
		t.Fatalf("reconnected client did not receive next event: %+v error=%v", nextPage, err)
	}

	//nolint:tagliatelle // JWT claim names are protocol-defined.
	var claims struct {
		Issuer   string `json:"iss"`
		Audience string `json:"aud"`
		Subject  string `json:"sub"`
		EventID  string `json:"event_id"`
		GrantID  string `json:"grant_id"`
		Sequence int64  `json:"sequence"`
		Version  int64  `json:"revocation_version"`
	}
	if err = jwt.Parse(
		context.Background(), page.Events[0].JWS, &claims, keys,
		jwt.WithAllowedAlgorithms(oidcprovider.OIDCSigningAlgorithm),
		jwt.WithIssuer("https://girdra.example"),
		jwt.WithAudience("chores"),
		jwt.WithClock(func() time.Time { return now }),
	); err != nil {
		t.Fatalf("generic client signature verification failed: %v", err)
	}

	if claims.Subject != "member-1" || claims.GrantID != "grant-a" ||
		claims.EventID != first.EventID || claims.Sequence != first.Sequence ||
		claims.Version != first.Version {
		t.Fatalf("signed event claims = %+v", claims)
	}

	// A generic client applies only revocation facts and retains the greatest
	// observed version, so replaying an older event cannot undo a newer one.
	revokedGrants := map[string]bool{}
	apply := func(event oidcprovider.SignedRevocation) {
		revokedGrants[event.GrantID] = true
	}
	apply(nextPage.Events[0])
	appliedSequence := nextPage.Events[0].Version

	replay, err := service.Revocations(context.Background(), "chores", "member-1", 0, 1)
	if err != nil || replay.Events[0].EventID != first.EventID {
		t.Fatalf("replayed page = %+v, error=%v", replay, err)
	}

	apply(replay.Events[0])

	appliedSequence = max(appliedSequence, replay.Events[0].Version)
	if appliedSequence != second.Version || !revokedGrants["grant-a"] || !revokedGrants["grant-b"] {
		t.Fatalf("out-of-order replay changed revocation state: version=%d grants=%v",
			appliedSequence, revokedGrants)
	}

	eventID := page.Events[0].EventID
	if err = service.AcknowledgeRevocation(context.Background(), "chores", "member-1", eventID); err != nil {
		t.Fatal(err)
	}

	if err = service.AcknowledgeRevocation(context.Background(), "chores", "member-1", eventID); err != nil {
		t.Fatalf("duplicate acknowledgement failed: %v", err)
	}

	if err = service.AcknowledgeRevocation(
		context.Background(),
		"other-app",
		"member-1",
		eventID,
	); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("cross-application acknowledgement = %v", err)
	}

	otherClient := oidcclient.Client{ID: "app:other", Key: "other"}
	otherService := oidcprovider.NewService(
		repository, memoryApplicationReader{value: otherClient},
		&memoryIdentities{}, keys,
	).WithClock(func() time.Time { return now }).
		WithIssuer(func() string { return "https://girdra.example" })

	otherPage, err := otherService.Revocations(context.Background(), "other", "member-1", 0, 50)
	if err != nil || len(otherPage.Events) != 0 {
		t.Fatalf("other application's feed leaked event: %+v, error=%v", otherPage, err)
	}
}

func TestMissingApplicationRoleDeniesAuthorizeExchangeRefreshAndUserInfo(t *testing.T) {
	now := time.Now().UTC()
	repository := newMemoryProviderRepository()
	client := oidcclient.Client{
		ID: "app:chores", Key: "chores", RedirectURIs: []string{"https://chores.test/cb"},
		ApplicationRoles: []string{"contributor"},
		RoleMappings:     map[string]string{"member": "contributor"},
	}
	identity := &memoryIdentities{value: oidcprovider.Identity{
		Subject: "member-1", Email: "member@example.test", Role: actor.RoleMember,
		Apps: []string{"chores"},
	}}
	keys := oidcprovider.NewSigningKeyManager(&memoryKeyStore{}).WithClock(func() time.Time { return now })
	service := oidcprovider.NewService(
		repository, memoryApplicationReader{value: client}, identity, keys,
	).WithClock(func() time.Time { return now }).WithIssuer(func() string { return "https://girdra.example" })

	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])
	person := actor.Actor{
		Email: identity.value.Email, MemberID: identity.value.Subject,
		Role: identity.value.Role, Apps: identity.value.Apps,
	}
	scopes := []string{oidcprovider.ScopeOpenID, oidcprovider.ScopeOffline}

	person.ApplicationRoleOverrides = map[string]string{"chores": "none"}
	if _, _, err := service.ValidateAuthorization(
		context.Background(), client.ID, client.RedirectURIs[0], challenge, "S256", "openid", person,
	); !errors.Is(err, oidcprovider.ErrDenied) {
		t.Fatalf("authorization without a resolved role = %v", err)
	}

	if _, err := service.Authorize(
		context.Background(), client.ID, client.RedirectURIs[0], challenge,
		"nonce", person, scopes, "browser",
	); !errors.Is(err, oidcprovider.ErrDenied) {
		t.Fatalf("direct authorize without a resolved role = %v", err)
	}

	person.ApplicationRoleOverrides = nil

	code, err := service.Authorize(
		context.Background(), client.ID, client.RedirectURIs[0], challenge,
		"nonce", person, scopes, "browser",
	)
	if err != nil {
		t.Fatal(err)
	}

	identity.value.ApplicationRoleOverrides = map[string]string{"chores": "none"}

	if _, err = service.ExchangeCode(
		context.Background(), code, client.ID, client.RedirectURIs[0], verifier,
	); !errors.Is(err, oidcprovider.ErrDenied) {
		t.Fatalf("exchange without a resolved role = %v", err)
	}

	identity.value.ApplicationRoleOverrides = nil

	code, err = service.Authorize(
		context.Background(), client.ID, client.RedirectURIs[0], challenge,
		"nonce", person, scopes, "browser",
	)
	if err != nil {
		t.Fatal(err)
	}

	pair, err := service.ExchangeCode(context.Background(), code, client.ID, client.RedirectURIs[0], verifier)
	if err != nil {
		t.Fatal(err)
	}

	identity.value.ApplicationRoleOverrides = map[string]string{"chores": "none"}

	if _, err = service.UserInfo(
		context.Background(),
		pair.AccessToken,
		"https://girdra.example",
	); !errors.Is(
		err,
		oidcprovider.ErrDenied,
	) {
		t.Fatalf("userinfo without a currently resolved role = %v", err)
	}

	if _, err = service.Refresh(
		context.Background(),
		pair.RefreshToken,
		client.ID,
	); !errors.Is(
		err,
		oidcprovider.ErrDenied,
	) {
		t.Fatalf("refresh without a currently resolved role = %v", err)
	}
}

func TestOwnerBypassesAppGrantButNotClientRedirectValidation(t *testing.T) {
	ctx := context.Background()
	client := oidcclient.Client{
		ID: "app:chores", Key: "chores", RedirectURIs: []string{"https://chores.test/cb"},
		ApplicationRoles: []string{"owner"}, RoleMappings: map[string]string{"owner": "owner"},
	}
	service := oidcprovider.NewService(
		newMemoryProviderRepository(), memoryApplicationReader{value: client},
		&memoryIdentities{value: oidcprovider.Identity{Subject: "owner:owner@example.test"}},
		nil,
	)
	person := actor.Owner("owner@example.test", "Owner", "")
	digest := sha256.Sum256([]byte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])

	if _, _, err := service.ValidateAuthorization(
		ctx, client.ID, client.RedirectURIs[0], challenge, "S256", "openid", person,
	); err != nil {
		t.Fatalf("owner access denied: %v", err)
	}

	if _, _, err := service.ValidateAuthorization(
		ctx, client.ID, "https://evil.test/cb", challenge, "S256", "openid", person,
	); !errors.Is(err, oidcprovider.ErrInvalidClient) {
		t.Fatalf("unregistered redirect accepted: %v", err)
	}
}

func TestAccountSessionListAndApplicationRevocationAreScopedToTheMember(t *testing.T) {
	now := time.Now().UTC()
	repository := newMemoryProviderRepository()
	client := oidcclient.Client{
		ID: "app:chores", Key: "chores", Name: "Chores",
		RedirectURIs:     []string{"https://chores.test/cb"},
		ApplicationRoles: []string{"contributor"},
		RoleMappings:     map[string]string{"member": "contributor"},
	}
	identity := &memoryIdentities{value: oidcprovider.Identity{
		Subject: "member-1", Email: "member@example.test", Name: "Member",
		Role: actor.RoleMember, Apps: []string{"chores"},
	}}
	keys := oidcprovider.NewSigningKeyManager(&memoryKeyStore{}).WithClock(func() time.Time { return now })
	service := oidcprovider.NewService(
		repository, memoryApplicationReader{value: client}, identity, keys,
	).WithClock(func() time.Time { return now }).WithIssuer(func() string { return "https://girdra.example" })

	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])
	person := actor.Actor{
		Email: identity.value.Email, MemberID: identity.value.Subject,
		Role: identity.value.Role, Apps: identity.value.Apps,
		ApplicationRoleOverrides: identity.value.ApplicationRoleOverrides,
	}

	code, err := service.Authorize(
		context.Background(), client.ID, client.RedirectURIs[0], challenge,
		"nonce", person, []string{oidcprovider.ScopeOpenID, oidcprovider.ScopeOffline},
		"mobile",
	)
	if err != nil {
		t.Fatal(err)
	}

	pair, err := service.ExchangeCode(
		context.Background(), code, client.ID, client.RedirectURIs[0], verifier,
	)
	if err != nil {
		t.Fatal(err)
	}

	sessions, err := service.ListSessions(context.Background(), identity.value.Email, now)
	if err != nil || len(sessions) != 1 || sessions[0].Device != "mobile" ||
		sessions[0].ClientKey != client.Key {
		t.Fatalf("active app sessions = %#v error=%v", sessions, err)
	}

	if err = service.RevokeAccountSession(
		context.Background(), "other@example.test", sessions[0].ID, now,
	); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-member session revocation = %v", err)
	}

	if err = service.RevokeApplication(
		context.Background(), identity.value.Email, client.Key, now,
	); err != nil {
		t.Fatal(err)
	}

	revocations, err := service.Revocations(
		context.Background(), client.Key, identity.value.Subject, 0, 10,
	)
	if err != nil || len(revocations.Events) != 1 ||
		revocations.Events[0].Kind != oidcprovider.RevocationApplicationAccess {
		t.Fatalf("app-access revocation feed=%+v error=%v", revocations, err)
	}

	if _, err = service.Refresh(
		context.Background(),
		pair.RefreshToken,
		client.ID,
	); !errors.Is(
		err,
		oidcprovider.ErrInvalidGrant,
	) {
		t.Fatalf("revoked app session refresh = %v", err)
	}
}
