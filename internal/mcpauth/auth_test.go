package mcpauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

type memoryRepo struct {
	clients           map[string]Client
	codes             map[string]Code
	tokens            map[string]Token
	authorizedClients []AuthorizedClient
	listedSubject     string
	revokedSubject    string
	revokedClient     string
	grantGenerations  map[string]uint64
}

func newMemory() *memoryRepo {
	return &memoryRepo{
		clients:          map[string]Client{},
		codes:            map[string]Code{},
		tokens:           map[string]Token{},
		grantGenerations: map[string]uint64{},
	}
}

type grantRevocationRaceRepo struct {
	*memoryRepo
	inserted chan struct{}
	resume   chan struct{}
}

func (r *grantRevocationRaceRepo) CreateTokens(
	ctx context.Context,
	access Token,
	refresh *Token,
) error {
	key := access.Subject + "\x00" + access.ClientID
	if access.GrantGeneration != r.grantGenerations[key] {
		return ErrInvalidGrant
	}

	close(r.inserted)
	<-r.resume

	if access.GrantGeneration != r.grantGenerations[key] {
		return ErrInvalidGrant
	}

	return r.memoryRepo.CreateTokens(ctx, access, refresh)
}

func TestAuthorizedClientManagementIsScopedToAuthenticatedSubject(t *testing.T) {
	repository := newMemory()
	expected := AuthorizedClient{
		ID: "public-client-id", Name: "Claude", Scopes: []string{ScopeRead, ScopeWrite},
	}
	repository.authorizedClients = []AuthorizedClient{expected}
	service := NewService(repository)

	clients, err := service.ListAuthorizedClients(context.Background(), "owner@example.com")
	if err != nil {
		t.Fatal(err)
	}

	if repository.listedSubject != "owner@example.com" || len(clients) != 1 ||
		clients[0].ID != expected.ID || clients[0].Name != expected.Name ||
		len(clients[0].Scopes) != 2 {
		t.Fatalf("authorized clients = %+v (subject %q)", clients, repository.listedSubject)
	}

	if err := service.RevokeClient(context.Background(), "owner@example.com", expected.ID); err != nil {
		t.Fatal(err)
	}

	if repository.revokedSubject != "owner@example.com" || repository.revokedClient != expected.ID {
		t.Fatalf("revoke scope = (%q, %q)", repository.revokedSubject, repository.revokedClient)
	}
}

func (m *memoryRepo) ListAuthorizedClients(
	_ context.Context,
	subject string,
	_ time.Time,
) ([]AuthorizedClient, error) {
	m.listedSubject = subject

	return m.authorizedClients, nil
}

func (m *memoryRepo) RevokeClient(
	_ context.Context,
	subject, clientID string,
	_ time.Time,
) error {
	m.revokedSubject, m.revokedClient = subject, clientID
	m.grantGenerations[subject+"\x00"+clientID]++

	return nil
}

func (m *memoryRepo) CurrentGrantGeneration(
	_ context.Context,
	subject, clientID string,
) (uint64, error) {
	return m.grantGenerations[subject+"\x00"+clientID], nil
}

func (m *memoryRepo) CreateClient(_ context.Context, v Client) error {
	m.clients[v.ID] = v

	return nil
}

func (m *memoryRepo) GetClient(_ context.Context, id string) (Client, error) {
	v, ok := m.clients[id]
	if !ok {
		return Client{}, ErrInvalidClient
	}

	return v, nil
}

func (m *memoryRepo) CreateCode(_ context.Context, v Code) error {
	m.codes[v.Hash] = v

	return nil
}

func (m *memoryRepo) ConsumeCode(
	_ context.Context,
	h string,
	now time.Time,
	binding CodeBinding,
) (Code, error) {
	v, ok := m.codes[h]
	if !ok || v.ArchivedAt != nil || !v.ExpiresAt.After(now) || v.ClientID != binding.ClientID ||
		v.RedirectURI != binding.RedirectURI ||
		v.Resource != binding.Resource ||
		v.Challenge != binding.Challenge {
		return Code{}, ErrInvalidGrant
	}

	v.ArchivedAt = &now
	m.codes[h] = v

	return v, nil
}

func (m *memoryRepo) CreateTokens(_ context.Context, a Token, r *Token) error {
	if a.GrantGeneration != m.grantGenerations[a.Subject+"\x00"+a.ClientID] {
		return ErrInvalidGrant
	}

	m.tokens[a.Hash] = a
	if r != nil {
		m.tokens[r.Hash] = *r
	}

	return nil
}

func (m *memoryRepo) GetAccessToken(
	_ context.Context,
	h string,
	now time.Time,
) (Token, error) {
	v, ok := m.tokens[h]
	if !ok || v.ArchivedAt != nil || !v.ExpiresAt.After(now) ||
		v.GrantGeneration != m.grantGenerations[v.Subject+"\x00"+v.ClientID] {
		return Token{}, ErrInvalidGrant
	}

	return v, nil
}

func (m *memoryRepo) RotateRefresh(
	_ context.Context,
	h string,
	now time.Time,
	a, n Token,
) (Token, error) {
	o, ok := m.tokens[h]
	if !ok {
		return Token{}, ErrInvalidGrant
	}

	if o.GrantGeneration != m.grantGenerations[o.Subject+"\x00"+o.ClientID] {
		return Token{}, ErrInvalidGrant
	}

	if o.ArchivedAt != nil {
		for k, v := range m.tokens {
			if v.FamilyID == o.FamilyID {
				v.ArchivedAt = &now
				m.tokens[k] = v
			}
		}

		return Token{}, ErrReuseDetected
	}

	o.ArchivedAt = &now
	m.tokens[h] = o
	a.Subject, a.FamilyID, a.Scopes = o.Subject, o.FamilyID, o.Scopes
	n.Subject, n.FamilyID, n.Scopes = o.Subject, o.FamilyID, o.Scopes
	a.GrantGeneration, n.GrantGeneration = o.GrantGeneration, o.GrantGeneration
	m.tokens[a.Hash] = a
	m.tokens[n.Hash] = n

	return a, nil
}

func (m *memoryRepo) Revoke(_ context.Context, h string, now time.Time) error {
	v, ok := m.tokens[h]
	if !ok {
		return nil
	}

	for k, x := range m.tokens {
		if x.FamilyID == v.FamilyID {
			x.ArchivedAt = &now
			m.tokens[k] = x
		}
	}

	return nil
}

func challenge(v string) string {
	h := sha256.Sum256([]byte(v))

	return base64.RawURLEncoding.EncodeToString(h[:])
}

func TestAuthorizationCodePKCEAndOneTimeUse(t *testing.T) {
	ctx := context.Background()
	r := newMemory()
	s := NewService(r)
	s.now = func() time.Time { return time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC) }

	c, e := s.Register(
		ctx,
		RegisterRequest{
			ClientName:   "Claude",
			RedirectURIs: []string{"https://client.example/callback"},
		},
	)
	if e != nil {
		t.Fatal(e)
	}

	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"

	sc, e := s.ValidateAuthorization(
		ctx,
		c.ID,
		c.RedirectURIs[0],
		challenge(verifier),
		"S256",
		"https://girdra.example/mcp",
		"girdra.write offline_access",
	)
	if e != nil {
		t.Fatal(e)
	}

	code, e := s.Authorize(
		ctx,
		c.ID,
		c.RedirectURIs[0],
		challenge(verifier),
		"https://girdra.example/mcp",
		"owner@example.com",
		sc,
	)
	if e != nil {
		t.Fatal(e)
	}

	pair, e := s.ExchangeCode(
		ctx,
		code,
		c.ID,
		c.RedirectURIs[0],
		verifier,
		"https://girdra.example/mcp",
	)
	if e != nil {
		t.Fatal(e)
	}

	if pair.AccessToken == "" || pair.RefreshToken == "" ||
		pair.ExpiresIn != 900 {
		t.Fatalf("unexpected pair: %+v", pair)
	}

	if _, e = s.ExchangeCode(ctx, code, c.ID, c.RedirectURIs[0], verifier, "https://girdra.example/mcp"); !errors.Is(
		e,
		ErrInvalidGrant,
	) {
		t.Fatalf("code reuse: %v", e)
	}
}

func TestClientRevocationInvalidatesConcurrentOldCodeButAllowsNewConsent(t *testing.T) {
	ctx := context.Background()
	repository := newMemory()
	service := NewService(repository)
	client := Client{ID: "claude", Name: "Claude", RedirectURIs: []string{"https://client.example/cb"}}
	repository.clients[client.ID] = client
	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	authorize := func() string {
		t.Helper()

		code, err := service.Authorize(
			ctx, client.ID, client.RedirectURIs[0], challenge(verifier),
			"https://girdra.example/mcp", "owner@example.com",
			[]string{ScopeRead, ScopeOffline},
		)
		if err != nil {
			t.Fatal(err)
		}

		return code
	}
	exchange := func(code string) (TokenPair, error) {
		return service.ExchangeCode(
			ctx, code, client.ID, client.RedirectURIs[0], verifier, "https://girdra.example/mcp",
		)
	}

	staleCode := authorize()

	if err := service.RevokeClient(ctx, "owner@example.com", client.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := exchange(staleCode); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("pre-revocation authorization code remained usable: %v", err)
	}

	freshPair, err := exchange(authorize())
	if err != nil || freshPair.AccessToken == "" {
		t.Fatalf("new consent after revocation failed: pair=%+v err=%v", freshPair, err)
	}
}

func TestClientRevocationWinsAgainstConcurrentCodeExchange(t *testing.T) {
	ctx := context.Background()
	repository := &grantRevocationRaceRepo{
		memoryRepo: newMemory(),
		inserted:   make(chan struct{}),
		resume:     make(chan struct{}),
	}
	service := NewService(repository)
	client := Client{ID: "claude", Name: "Claude", RedirectURIs: []string{"https://client.example/cb"}}
	repository.clients[client.ID] = client
	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"

	code, err := service.Authorize(
		ctx, client.ID, client.RedirectURIs[0], challenge(verifier),
		"https://girdra.example/mcp", "owner@example.com", []string{ScopeRead, ScopeOffline},
	)
	if err != nil {
		t.Fatal(err)
	}

	exchangeResult := make(chan error, 1)

	go func() {
		_, err := service.ExchangeCode(
			ctx, code, client.ID, client.RedirectURIs[0], verifier, "https://girdra.example/mcp",
		)
		exchangeResult <- err
	}()

	<-repository.inserted

	if err := service.RevokeClient(ctx, "owner@example.com", client.ID); err != nil {
		t.Fatal(err)
	}

	close(repository.resume)

	if err := <-exchangeResult; !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("concurrent authorization exchange returned %v, want invalid_grant", err)
	}

	if len(repository.tokens) != 0 {
		t.Fatalf("concurrent grant left active tokens after revocation: %+v", repository.tokens)
	}
}

func TestExactResourceAndRefreshReuse(t *testing.T) {
	ctx := context.Background()
	r := newMemory()
	s := NewService(r)
	now := time.Now().UTC()
	s.now = func() time.Time { return now }
	r.clients["c"] = Client{
		ID:           "c",
		RedirectURIs: []string{"https://x.example/cb"},
	}
	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	code, _ := s.Authorize(
		ctx,
		"c",
		"https://x.example/cb",
		challenge(verifier),
		"https://girdra.example/mcp",
		"u",
		[]string{ScopeRead, ScopeOffline},
	)

	pair, _ := s.ExchangeCode(
		ctx,
		code,
		"c",
		"https://x.example/cb",
		verifier,
		"https://girdra.example/mcp",
	)
	if _, e := s.Authenticate(ctx, pair.AccessToken, "https://girdra.example/mcp/"); !errors.Is(
		e,
		ErrInvalidGrant,
	) {
		t.Fatalf("resource accepted: %v", e)
	}

	next, e := s.Refresh(
		ctx,
		pair.RefreshToken,
		"c",
		"https://girdra.example/mcp",
		"",
	)
	if e != nil || next.RefreshToken == "" {
		t.Fatalf("refresh: %+v %v", next, e)
	}

	if _, e = s.Refresh(ctx, pair.RefreshToken, "c", "https://girdra.example/mcp", ""); !errors.Is(
		e,
		ErrReuseDetected,
	) {
		t.Fatalf("reuse not detected: %v", e)
	}

	if _, e = s.Authenticate(ctx, next.AccessToken, "https://girdra.example/mcp"); !errors.Is(
		e,
		ErrInvalidGrant,
	) {
		t.Fatalf("family not revoked: %v", e)
	}
}

type settingsRepo struct{ value settings.RuntimeSettings }

func (r *settingsRepo) Get(
	context.Context,
) (settings.RuntimeSettings, error) {
	return r.value, nil
}

func (r *settingsRepo) Save(
	_ context.Context,
	v settings.RuntimeSettings,
) (settings.RuntimeSettings, error) {
	if v.Version != r.value.Version {
		return settings.RuntimeSettings{}, domain.ErrConflict
	}

	v.Version++
	r.value = v

	return v, nil
}

type settingsClock struct{ now time.Time }

func (c settingsClock) Now() time.Time { return c.now }

type runtimeBuilder struct{}

func (runtimeBuilder) Build(
	context.Context,
	settings.State,
) (any, error) {
	return struct{}{}, nil
}

func TestRuntimeTTLsHotReload(t *testing.T) {
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	repository := &settingsRepo{
		value: settings.RuntimeSettings{
			AuthDisabled:              true,
			SessionSecret:             "a secret long enough for runtime settings",
			MCPEnabled:                true,
			MCPPublicBaseURL:          "http://girdra.example",
			MCPAllowedOrigins:         []string{"http://girdra.example"},
			MCPCodeTTLSeconds:         120,
			MCPAccessTokenTTLSeconds:  600,
			MCPRefreshTokenTTLSeconds: 3600,
			MCPSessionTimeoutSeconds:  300,
			Version:                   1,
			UpdatedAt:                 now,
		},
	}

	controller := settings.NewController(
		settings.NewService(repository, settingsClock{now}),
		runtimeBuilder{},
		zap.NewNop(),
		"development",
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	tokens := newMemory()
	service := NewRuntimeService(tokens, controller)

	service.now = func() time.Time { return now }
	if _, err := service.Authorize(
		context.Background(),
		"c",
		"https://client.example/cb",
		"challenge",
		"http://girdra.example/mcp",
		"u",
		[]string{ScopeRead},
	); err != nil {
		t.Fatal(err)
	}

	for _, code := range tokens.codes {
		if code.ExpiresAt.Sub(now) != 120*time.Second {
			t.Fatalf("code ttl %s", code.ExpiresAt.Sub(now))
		}
	}

	updated := repository.value
	updated.MCPCodeTTLSeconds = 180
	updated.MCPAccessTokenTTLSeconds = 900

	updated.MCPRefreshTokenTTLSeconds = 7200
	if _, err := controller.Update(context.Background(), updated); err != nil {
		t.Fatal(err)
	}

	pair, err := service.issue(
		context.Background(),
		"c",
		"u",
		"http://girdra.example/mcp",
		[]string{ScopeRead, ScopeOffline},
		"",
		0,
	)
	if err != nil {
		t.Fatal(err)
	}

	if pair.ExpiresIn != 900 {
		t.Fatalf("expires_in %d", pair.ExpiresIn)
	}

	access := tokens.tokens[Hash(pair.AccessToken)]

	refresh := tokens.tokens[Hash(pair.RefreshToken)]
	if access.ExpiresAt.Sub(now) != 900*time.Second ||
		refresh.ExpiresAt.Sub(now) != 7200*time.Second {
		t.Fatalf(
			"access=%s refresh=%s",
			access.ExpiresAt.Sub(now),
			refresh.ExpiresAt.Sub(now),
		)
	}
}

func TestRegistrationRejectsUnsafeRedirectsAndScopes(t *testing.T) {
	s := NewService(newMemory())
	if _, e := s.Register(
		context.Background(),
		RegisterRequest{ClientName: "x", RedirectURIs: []string{"http://evil.example/cb"}},
	); !errors.Is(
		e,
		ErrInvalidRequest,
	) {
		t.Fatalf("unsafe redirect: %v", e)
	}

	if _, e := parseScopes("girdra.admin"); !errors.Is(e, ErrInvalidScope) {
		t.Fatalf("scope: %v", e)
	}
}

func TestInvalidExchangeDoesNotConsumeCode(t *testing.T) {
	ctx := context.Background()
	s := NewService(newMemory())
	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	code, err := s.Authorize(
		ctx,
		"client",
		"https://client.example/cb",
		challenge(verifier),
		"https://girdra.example/mcp",
		"owner",
		[]string{ScopeRead},
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = s.ExchangeCode(
		ctx,
		code,
		"client",
		"https://client.example/cb",
		"invalid",
		"https://girdra.example/mcp",
	); !errors.Is(
		err,
		ErrInvalidGrant,
	) {
		t.Fatal(err)
	}

	if _, err = s.ExchangeCode(
		ctx,
		code,
		"client",
		"https://client.example/cb",
		verifier,
		"https://girdra.example/mcp",
	); err != nil {
		t.Fatal(err)
	}
}
