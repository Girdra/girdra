// Package oidcclient owns the registered public applications. MCP dynamic
// clients are deliberately not part of this registry.
package oidcclient

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	ErrInvalid  = errors.New("invalid OIDC application")
	ErrConflict = errors.New("OIDC application changed")
	ErrNotFound = errors.New("OIDC application not found")
)

var (
	keyPattern  = regexp.MustCompile(`^[a-z][a-z0-9-]{1,62}$`)
	rolePattern = regexp.MustCompile(`^[a-z][a-z0-9:_-]{0,63}$`)
)

type Client struct {
	ID                    string                `json:"clientId"`
	Key                   string                `json:"key"`
	Name                  string                `json:"name"`
	RedirectURIs          []string              `json:"redirectUris"`
	ApplicationRoles      []string              `json:"applicationRoles"`
	RoleMappings          map[string]string     `json:"roleMappings"`
	CredentialGrantPolicy CredentialGrantPolicy `json:"credentialGrantPolicy"`
	Version               uint64                `json:"version"`
	CreatedAt             time.Time             `json:"createdAt"`
	ArchivedAt            *time.Time            `json:"archivedAt,omitempty"`
}

// CredentialGrantPolicy is optional for existing client documents. A zero
// lifetime disables credential-grant issuance until an owner configures it.
type CredentialGrantPolicy struct {
	MaxTTLSeconds     int64    `json:"maxTtlSeconds,omitempty"`
	RevocationVersion uint64   `json:"revocationVersion,omitempty"`
	AllowedRPIDs      []string `json:"allowedRpIds,omitempty"`
	AllowedClaims     []string `json:"allowedClaims,omitempty"`
	AllowedScopes     []string `json:"allowedScopes,omitempty"`
	AllowedActions    []string `json:"allowedActions,omitempty"`
}

var girdraRoles = []string{"owner", "admin", "member", "reader"}

const noApplicationRole = "none"

// ConfigureRoles updates an application's role catalogue and Girdra-role mapping.
// A configured mapping may only point to a role in the submitted catalogue.
func (s *Service) ConfigureRoles(
	ctx context.Context,
	key string,
	roles []string,
	mappings map[string]string,
	version uint64,
) (Client, error) {
	if !validKey(key) || version == 0 || !validRoleCatalog(roles) || !validGirdraRoleMappings(mappings) {
		return Client{}, ErrInvalid
	}

	allowed := make(map[string]bool, len(roles))
	for _, role := range roles {
		allowed[role] = true
	}

	for _, mapped := range mappings {
		if mapped != "" && mapped != noApplicationRole && !allowed[mapped] {
			return Client{}, ErrRoleInUse
		}
	}

	current, err := s.repo.Get(ctx, key)
	if err != nil {
		return Client{}, err
	}

	if current.ArchivedAt != nil {
		return Client{}, ErrNotFound
	}

	if current.Version != version {
		return Client{}, ErrConflict
	}

	for _, role := range current.ApplicationRoles {
		if allowed[role] {
			continue
		}

		if s.roleUsage == nil {
			return Client{}, ErrRoleInUse
		}

		inUse, checkErr := s.roleUsage.IsApplicationRoleInUse(ctx, key, role)
		if checkErr != nil {
			return Client{}, checkErr
		}

		if inUse {
			return Client{}, ErrRoleInUse
		}
	}

	current.ApplicationRoles = append([]string{}, roles...)
	current.RoleMappings = cloneMappings(mappings)

	return s.repo.Save(ctx, current, version)
}

// ConfigureCredentialGrantPolicy persists the per-application issuance limit.
// A zero lifetime disables issuance; positive limits are clamped to this
// configured value before the later grant-issuance step.
func (s *Service) ConfigureCredentialGrantPolicy(
	ctx context.Context,
	key string,
	policy CredentialGrantPolicy,
	version uint64,
) (Client, error) {
	if !validKey(key) || version == 0 || !validCredentialGrantPolicy(policy) {
		return Client{}, ErrInvalid
	}

	current, err := s.repo.Get(ctx, key)
	if err != nil {
		return Client{}, err
	}

	if current.ArchivedAt != nil {
		return Client{}, ErrNotFound
	}

	if current.Version != version {
		return Client{}, ErrConflict
	}

	policy.RevocationVersion = current.CredentialGrantPolicy.RevocationVersion
	current.CredentialGrantPolicy = cloneCredentialGrantPolicy(policy)

	return s.repo.Save(ctx, current, version)
}

func validCredentialGrantPolicy(policy CredentialGrantPolicy) bool {
	maxDurationSeconds := (1<<63 - 1) / int64(time.Second)
	if policy.MaxTTLSeconds < 0 ||
		policy.MaxTTLSeconds > maxDurationSeconds ||
		!validCredentialGrantClaims(policy.AllowedClaims) ||
		!validPolicyValues(policy.AllowedScopes) ||
		!validPolicyValues(policy.AllowedActions) ||
		!validAllowedRPIDs(policy.AllowedRPIDs) {
		return false
	}

	return true
}

func validCredentialGrantClaims(claims []string) bool {
	if !validPolicyValues(claims) {
		return false
	}

	for _, claim := range claims {
		if claim != "roles" && claim != "apps" {
			return false
		}
	}

	return true
}

func validPolicyValues(values []string) bool {
	if len(values) > 64 {
		return false
	}

	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if value == "" || len(value) > 256 || strings.TrimSpace(value) != value ||
			strings.ContainsAny(value, "\r\n\t") || seen[value] {
			return false
		}

		seen[value] = true
	}

	return true
}

func validAllowedRPIDs(values []string) bool {
	if len(values) > 64 {
		return false
	}

	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if value == "" || len(value) > 253 || strings.TrimSpace(value) != value ||
			strings.ContainsAny(value, "/:@ \t\r\n") || seen[value] {
			return false
		}

		seen[value] = true
	}

	return true
}

func cloneCredentialGrantPolicy(policy CredentialGrantPolicy) CredentialGrantPolicy {
	policy.AllowedClaims = append([]string{}, policy.AllowedClaims...)
	policy.AllowedScopes = append([]string{}, policy.AllowedScopes...)
	policy.AllowedActions = append([]string{}, policy.AllowedActions...)
	policy.AllowedRPIDs = append([]string{}, policy.AllowedRPIDs...)

	return policy
}

// ErrRoleInUse prevents deleting an application role still referenced by a mapping.
var ErrRoleInUse = errors.New("OIDC application role is in use")

func validRoleCatalog(roles []string) bool {
	if len(roles) > 100 {
		return false
	}

	seen := make(map[string]bool, len(roles))
	for _, role := range roles {
		if !rolePattern.MatchString(role) || role == noApplicationRole || seen[role] {
			return false
		}

		seen[role] = true
	}

	return true
}

func validGirdraRoleMappings(mappings map[string]string) bool {
	if len(mappings) > len(girdraRoles) {
		return false
	}

	validGirdraRole := make(map[string]bool, len(girdraRoles))
	for _, role := range girdraRoles {
		validGirdraRole[role] = true
	}

	for girdraRole, appRole := range mappings {
		if !validGirdraRole[girdraRole] ||
			(appRole != "" && appRole != noApplicationRole && !rolePattern.MatchString(appRole)) {
			return false
		}
	}

	return true
}

func cloneMappings(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}

	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}

	return result
}

type Repository interface {
	Create(context.Context, Client) error
	List(context.Context) ([]Client, error)
	Get(context.Context, string) (Client, error)
	Save(context.Context, Client, uint64) (Client, error)
}

type RoleUsageReader interface {
	IsApplicationRoleInUse(context.Context, string, string) (bool, error)
}

type Service struct {
	repo      Repository
	roleUsage RoleUsageReader
	now       func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) WithRoleUsageReader(reader RoleUsageReader) *Service {
	s.roleUsage = reader

	return s
}

func (s *Service) List(ctx context.Context) ([]Client, error) { return s.repo.List(ctx) }

func (s *Service) Get(ctx context.Context, key string) (Client, error) {
	if !validKey(key) {
		return Client{}, ErrNotFound
	}

	return s.repo.Get(ctx, key)
}

func (s *Service) Create(ctx context.Context, key, name string, redirects []string) (Client, error) {
	if !validKey(key) || !validName(name) || !validRedirects(redirects) {
		return Client{}, ErrInvalid
	}

	client := Client{
		ID: "app:" + key, Key: key, Name: strings.TrimSpace(name),
		RedirectURIs: append([]string(nil), redirects...), Version: 1, CreatedAt: s.now(),
	}
	if err := s.repo.Create(ctx, client); err != nil {
		return Client{}, err
	}

	return client, nil
}

func (s *Service) Update(ctx context.Context, key, name string, redirects []string, version uint64) (Client, error) {
	if !validKey(key) || !validName(name) || !validRedirects(redirects) || version == 0 {
		return Client{}, ErrInvalid
	}

	current, err := s.repo.Get(ctx, key)
	if err != nil {
		return Client{}, err
	}

	if current.ArchivedAt != nil {
		return Client{}, ErrNotFound
	}

	current.Name = strings.TrimSpace(name)

	current.RedirectURIs = append([]string(nil), redirects...)

	return s.repo.Save(ctx, current, version)
}

func (s *Service) Disable(ctx context.Context, key string, version uint64) (Client, error) {
	if !validKey(key) || version == 0 {
		return Client{}, ErrInvalid
	}

	current, err := s.repo.Get(ctx, key)
	if err != nil {
		return Client{}, err
	}

	if current.ArchivedAt != nil {
		return Client{}, ErrNotFound
	}

	now := s.now()
	current.ArchivedAt = &now

	return s.repo.Save(ctx, current, version)
}

func validKey(key string) bool {
	return keyPattern.MatchString(key) && key != "girdra" && key != "google" && key != "mcp"
}

func validName(name string) bool {
	return len(strings.TrimSpace(name)) > 0 && len(name) <= 120
}

// Keep the raw URI: authorization and token exchange must compare it byte for
// byte, never normalize an origin, path, query, trailing slash or port.
func validRedirects(values []string) bool {
	if len(values) == 0 || len(values) > 20 {
		return false
	}

	seen := map[string]bool{}
	for _, raw := range values {
		if len(raw) > 2048 || strings.TrimSpace(raw) != raw || seen[raw] {
			return false
		}

		seen[raw] = true

		u, err := url.Parse(raw)
		if err != nil || u.Opaque != "" || u.User != nil || u.Host == "" ||
			u.Fragment != "" || u.RawFragment != "" || u.Hostname() == "" ||
			strings.Contains(u.Host, "*") || strings.Contains(u.Host, "\\") ||
			strings.ContainsAny(raw, "\r\n\t") {
			return false
		}

		loopback := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
		if u.Scheme != "https" && (u.Scheme != "http" || !loopback) {
			return false
		}
		// Reject ambiguous authorities and invalid ports rather than relying
		// on URL normalization by a browser/client.
		if u.Port() == "" && strings.HasSuffix(u.Host, ":") {
			return false
		}
	}

	return true
}
