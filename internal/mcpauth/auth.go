package mcpauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/NyeKo-ItL/jwt"
	"go.girdra.dev/girdra/internal/settings"
	"go.girdra.dev/girdra/internal/technical"
)

const (
	ScopeRead    = string(technical.MCPScopeRead)
	ScopeWrite   = string(technical.MCPScopeWrite)
	ScopeOffline = string(technical.MCPScopeOffline)
	AccessTTL    = 15 * time.Minute
	CodeTTL      = 5 * time.Minute
)

var (
	ErrInvalidClient  = errors.New("invalid_client")
	ErrInvalidGrant   = errors.New("invalid_grant")
	ErrInvalidRequest = errors.New("invalid_request")
	ErrInvalidScope   = errors.New("invalid_scope")
	ErrReuseDetected  = errors.New("refresh_token_reuse_detected")
)

type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
	CreatedAt    time.Time
	ArchivedAt   *time.Time
}
type Code struct {
	Hash, ClientID, RedirectURI, Challenge, Resource, Subject string
	Scopes                                                    []string
	ExpiresAt, CreatedAt                                      time.Time
	ArchivedAt                                                *time.Time
	GrantGeneration                                           uint64
}
type CodeBinding struct {
	ClientID, RedirectURI, Resource, Challenge string
}

type Token struct {
	Hash, ClientID, Subject, Resource, FamilyID, Kind string
	Scopes                                            []string
	ExpiresAt, CreatedAt                              time.Time
	ArchivedAt                                        *time.Time
	GrantGeneration                                   uint64
}
type AuthorizedClient struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

type ClientManagementRepository interface {
	ListAuthorizedClients(context.Context, string, time.Time) ([]AuthorizedClient, error)
	RevokeClient(context.Context, string, string, time.Time) error
}

type Repository interface {
	CreateClient(context.Context, Client) error
	GetClient(context.Context, string) (Client, error)
	CreateCode(context.Context, Code) error
	ConsumeCode(context.Context, string, time.Time, CodeBinding) (Code, error)
	CreateTokens(context.Context, Token, *Token) error
	GetAccessToken(context.Context, string, time.Time) (Token, error)
	RotateRefresh(
		context.Context,
		string,
		time.Time,
		Token,
		Token,
	) (Token, error)
	Revoke(context.Context, string, time.Time) error
	CurrentGrantGeneration(context.Context, string, string) (uint64, error)
}
type Service struct {
	repo    Repository
	runtime *settings.Controller
	now     func() time.Time
}

func (s *Service) ListAuthorizedClients(
	ctx context.Context,
	subject string,
) ([]AuthorizedClient, error) {
	repository, ok := s.repo.(ClientManagementRepository)
	if !ok {
		return nil, errors.New("MCP client management is not configured")
	}

	return repository.ListAuthorizedClients(ctx, subject, s.now())
}

func (s *Service) RevokeClient(ctx context.Context, subject, clientID string) error {
	repository, ok := s.repo.(ClientManagementRepository)
	if !ok {
		return errors.New("MCP client management is not configured")
	}

	return repository.RevokeClient(ctx, subject, clientID, s.now())
}

type (
	RuntimeConfig    struct{ CodeTTL, AccessTTL, RefreshTTL time.Duration }
	runtimeConfigKey struct{}
)

func WithRuntimeConfig(
	ctx context.Context,
	value settings.RuntimeSettings,
) context.Context {
	return context.WithValue(
		ctx,
		runtimeConfigKey{},
		RuntimeConfig{
			CodeTTL:    settings.SecondsDuration(value.MCPCodeTTLSeconds),
			AccessTTL:  settings.SecondsDuration(value.MCPAccessTokenTTLSeconds),
			RefreshTTL: settings.SecondsDuration(value.MCPRefreshTokenTTLSeconds),
		},
	)
}

func NewService(repo Repository, runtime ...*settings.Controller) *Service {
	s := &Service{repo: repo, now: func() time.Time { return time.Now().UTC() }}
	if len(runtime) > 0 {
		s.runtime = runtime[0]
	}

	return s
}

func NewRuntimeService(repo Repository, runtime *settings.Controller) *Service {
	return NewService(repo, runtime)
}

func (s *Service) config(ctx context.Context) RuntimeConfig {
	if cfg, ok := ctx.Value(runtimeConfigKey{}).(RuntimeConfig); ok {
		return cfg
	}

	cfg := RuntimeConfig{
		CodeTTL:    CodeTTL,
		AccessTTL:  AccessTTL,
		RefreshTTL: 30 * 24 * time.Hour,
	}
	if s.runtime == nil {
		return cfg
	}

	snapshot := s.runtime.Current()
	if snapshot == nil {
		return cfg
	}

	value := snapshot.State.Settings
	cfg.CodeTTL = settings.SecondsDuration(value.MCPCodeTTLSeconds)
	cfg.AccessTTL = settings.SecondsDuration(value.MCPAccessTokenTTLSeconds)
	cfg.RefreshTTL = settings.SecondsDuration(value.MCPRefreshTokenTTLSeconds)

	return cfg
}

type RegisterRequest struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method,omitempty"`
	GrantTypes              []string `json:"grant_types,omitempty"`
	ResponseTypes           []string `json:"response_types,omitempty"`
}

func (s *Service) Register(
	ctx context.Context,
	in RegisterRequest,
) (Client, error) {
	if strings.TrimSpace(in.ClientName) == "" || len(in.ClientName) > 256 || len(in.RedirectURIs) == 0 ||
		len(in.RedirectURIs) > 10 ||
		(in.TokenEndpointAuthMethod != "" && in.TokenEndpointAuthMethod != "none") {
		return Client{}, ErrInvalidRequest
	}

	seen := map[string]bool{}
	for _, raw := range in.RedirectURIs {
		if len(raw) > 2048 || !validRedirect(raw) || seen[raw] {
			return Client{}, ErrInvalidRequest
		}

		seen[raw] = true
	}

	id, err := random()
	if err != nil {
		return Client{}, err
	}

	c := Client{
		ID:           id,
		Name:         strings.TrimSpace(in.ClientName),
		RedirectURIs: append([]string(nil), in.RedirectURIs...),
		CreatedAt:    s.now(),
	}

	return c, s.repo.CreateClient(ctx, c)
}

func validRedirect(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Fragment != "" || u.User != nil {
		return false
	}

	return u.Scheme == "https" && u.Host != "" ||
		u.Scheme == "http" &&
			(u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost")
}

func (s *Service) ValidateAuthorization(
	ctx context.Context,
	clientID, redirectURI, challenge, method, resource, scope string,
) ([]string, error) {
	c, e := s.repo.GetClient(ctx, clientID)
	if e != nil || c.ArchivedAt != nil {
		return nil, ErrInvalidClient
	}

	if !contains(c.RedirectURIs, redirectURI) || len(challenge) < 43 ||
		len(challenge) > 128 ||
		method != "S256" ||
		resource == "" {
		return nil, ErrInvalidRequest
	}

	return parseScopes(scope)
}

func (s *Service) Authorize(
	ctx context.Context,
	clientID, redirectURI, challenge, resource, subject string,
	scopes []string,
) (string, error) {
	raw, e := random()
	if e != nil {
		return "", e
	}

	now, cfg := s.now(), s.config(ctx)

	generation, err := s.repo.CurrentGrantGeneration(ctx, subject, clientID)
	if err != nil {
		return "", err
	}

	c := Code{
		Hash:            Hash(raw),
		ClientID:        clientID,
		RedirectURI:     redirectURI,
		Challenge:       challenge,
		Resource:        resource,
		Subject:         subject,
		Scopes:          scopes,
		CreatedAt:       now,
		ExpiresAt:       now.Add(cfg.CodeTTL),
		GrantGeneration: generation,
	}
	if e = s.repo.CreateCode(ctx, c); e != nil {
		return "", e
	}

	return raw, nil
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope"`
}

func (s *Service) ExchangeCode(
	ctx context.Context,
	raw, clientID, redirectURI, verifier, resource string,
) (TokenPair, error) {
	if len(verifier) < 43 || len(verifier) > 128 {
		return TokenPair{}, ErrInvalidGrant
	}

	digest := sha256.Sum256([]byte(verifier))
	binding := CodeBinding{
		ClientID: clientID, RedirectURI: redirectURI, Resource: resource,
		Challenge: base64.RawURLEncoding.EncodeToString(digest[:]),
	}

	code, e := s.repo.ConsumeCode(ctx, Hash(raw), s.now(), binding)
	if e != nil {
		return TokenPair{}, ErrInvalidGrant
	}

	if code.ClientID != clientID || code.RedirectURI != redirectURI ||
		code.Resource != resource ||
		!verifyPKCE(verifier, code.Challenge) {
		return TokenPair{}, ErrInvalidGrant
	}

	return s.issue(
		ctx,
		code.ClientID,
		code.Subject,
		code.Resource,
		code.Scopes,
		"",
		code.GrantGeneration,
	)
}

func (s *Service) Refresh(
	ctx context.Context,
	raw, clientID, resource, requested string,
) (TokenPair, error) {
	now, cfg := s.now(), s.config(ctx)
	oldHash := Hash(raw)

	scopes, e := parseOptionalScopes(requested)
	if e != nil {
		return TokenPair{}, e
	}

	accessRaw, e := random()
	if e != nil {
		return TokenPair{}, e
	}

	refreshRaw, e := random()
	if e != nil {
		return TokenPair{}, e
	}
	// Repository validates client/resource/subset and fills rotation atomically from the old token.
	a := Token{
		Hash:      Hash(accessRaw),
		ClientID:  clientID,
		Resource:  resource,
		Scopes:    scopes,
		Kind:      "access",
		CreatedAt: now,
		ExpiresAt: now.Add(cfg.AccessTTL),
	}
	r := Token{
		Hash:      Hash(refreshRaw),
		ClientID:  clientID,
		Resource:  resource,
		Scopes:    scopes,
		Kind:      "refresh",
		CreatedAt: now,
		ExpiresAt: now.Add(cfg.RefreshTTL),
	}

	rotated, e := s.repo.RotateRefresh(ctx, oldHash, now, a, r)
	if e != nil {
		return TokenPair{}, e
	}

	return TokenPair{
		accessRaw,
		"Bearer",
		int64(cfg.AccessTTL.Seconds()),
		refreshRaw,
		strings.Join(rotated.Scopes, " "),
	}, nil
}

func (s *Service) issue(
	ctx context.Context,
	clientID, subject, resource string,
	scopes []string,
	family string,
	generation uint64,
) (TokenPair, error) {
	now, cfg := s.now(), s.config(ctx)

	ar, e := random()
	if e != nil {
		return TokenPair{}, e
	}

	if family == "" {
		family, _ = random()
	}

	a := Token{
		Hash:            Hash(ar),
		ClientID:        clientID,
		Subject:         subject,
		Resource:        resource,
		FamilyID:        family,
		Kind:            "access",
		Scopes:          scopes,
		CreatedAt:       now,
		ExpiresAt:       now.Add(cfg.AccessTTL),
		GrantGeneration: generation,
	}

	var (
		rr string
		rt *Token
	)

	if contains(scopes, ScopeOffline) {
		rr, e = random()
		if e != nil {
			return TokenPair{}, e
		}

		t := Token{
			Hash:            Hash(rr),
			ClientID:        clientID,
			Subject:         subject,
			Resource:        resource,
			FamilyID:        family,
			Kind:            "refresh",
			Scopes:          scopes,
			CreatedAt:       now,
			ExpiresAt:       now.Add(cfg.RefreshTTL),
			GrantGeneration: generation,
		}
		rt = &t
	}

	if e = s.repo.CreateTokens(ctx, a, rt); e != nil {
		return TokenPair{}, e
	}

	return TokenPair{
		ar,
		"Bearer",
		int64(cfg.AccessTTL.Seconds()),
		rr,
		strings.Join(scopes, " "),
	}, nil
}

func (s *Service) Authenticate(
	ctx context.Context,
	raw, resource string,
) (Token, error) {
	if raw == "" {
		return Token{}, ErrInvalidGrant
	}

	t, e := s.repo.GetAccessToken(ctx, Hash(raw), s.now())
	if e != nil || t.Resource != resource {
		return Token{}, ErrInvalidGrant
	}

	return t, nil
}

func (s *Service) Revoke(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}

	_ = s.repo.Revoke(ctx, Hash(raw), s.now())

	return nil
}

func parseScopes(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, ErrInvalidScope
	}

	return parseOptionalScopes(raw)
}

func parseOptionalScopes(raw string) ([]string, error) {
	values := strings.Fields(raw)
	seen := map[string]bool{}

	for _, v := range values {
		if v != ScopeRead && v != ScopeWrite && v != ScopeOffline {
			return nil, ErrInvalidScope
		}

		seen[v] = true
	}

	if seen[ScopeWrite] {
		seen[ScopeRead] = true
	}

	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}

	sort.Strings(out)

	return out, nil
}

func verifyPKCE(v, c string) bool {
	h := sha256.Sum256([]byte(v))

	return base64.RawURLEncoding.EncodeToString(h[:]) == c && len(v) >= 43 &&
		len(v) <= 128
}

// Hash is the at-rest digest for every opaque credential this package stores
// (authorization codes, access and refresh tokens). It delegates to
// jwt.HashOpaqueToken so hashing and constant-time comparison come from one audited
// implementation.
func Hash(v string) string {
	return jwt.HashOpaqueToken(v)
}

func random() (string, error) {
	b := make([]byte, 32)
	_, e := rand.Read(b)

	return base64.RawURLEncoding.EncodeToString(b), e
}

func contains(v []string, w string) bool {
	return slices.Contains(v, w)
}
func HasScope(t Token, scope string) bool { return contains(t.Scopes, scope) }
func ValidateResource(got, want string) error {
	if got != want {
		return fmt.Errorf("%w: resource mismatch", ErrInvalidRequest)
	}

	return nil
}
