package oidcclient

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memory struct{ values map[string]Client }

type roleUsage struct {
	inUse bool
	err   error
}

func (r roleUsage) IsApplicationRoleInUse(context.Context, string, string) (bool, error) {
	return r.inUse, r.err
}

func (m *memory) Create(_ context.Context, v Client) error {
	if _, exists := m.values[v.Key]; exists {
		return ErrConflict
	}

	m.values[v.Key] = v

	return nil
}

func (m *memory) List(context.Context) ([]Client, error) {
	out := make([]Client, 0, len(m.values))
	for _, v := range m.values {
		out = append(out, v)
	}

	return out, nil
}

func (m *memory) Get(_ context.Context, key string) (Client, error) {
	v, exists := m.values[key]
	if !exists {
		return Client{}, ErrNotFound
	}

	return v, nil
}

func (m *memory) Save(_ context.Context, v Client, version uint64) (Client, error) {
	if m.values[v.Key].Version != version {
		return Client{}, ErrConflict
	}

	v.Version++
	m.values[v.Key] = v

	return v, nil
}

func TestPublicApplicationRegistrationAndVersioning(t *testing.T) {
	ctx := context.Background()
	repo := &memory{values: map[string]Client{}}
	s := NewService(repo)
	s.now = func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) }
	uri := "https://chores.example/callback?from=girdra"

	v, err := s.Create(ctx, "chores", " Chores ", []string{uri})
	if err != nil || v.ID != "app:chores" || v.Name != "Chores" || v.Version != 1 {
		t.Fatalf("create = %+v, %v", v, err)
	}

	if _, err := s.Create(ctx, "chores", "Again", []string{uri}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate key = %v", err)
	}

	if _, err := s.Update(ctx, "chores", "Chores 2", []string{uri + "2"}, 1); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Update(ctx, "chores", "stale", []string{uri}, 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale update = %v", err)
	}

	v, err = s.Disable(ctx, "chores", 2)
	if err != nil || v.ArchivedAt == nil || v.Version != 3 {
		t.Fatalf("disable = %+v, %v", v, err)
	}

	if _, err := s.Update(ctx, "chores", "revived", []string{uri}, 3); !errors.Is(err, ErrNotFound) {
		t.Fatalf("disabled client updated: %v", err)
	}

	if _, err := s.Create(ctx, "chores", "new", []string{uri}); !errors.Is(err, ErrConflict) {
		t.Fatalf("disabled key reused: %v", err)
	}
}

func TestRedirectRegistrationRejectsAmbiguousAndUnsafeURIs(t *testing.T) {
	allowed := []string{
		"https://app.example/callback",
		"https://app.example:8443/callback?src=girdra",
		"http://localhost:3000/callback",
		"http://127.0.0.1:3000/callback",
		"http://[::1]:3000/callback",
	}
	if !validRedirects(allowed) {
		t.Fatal("safe exact URIs rejected")
	}

	for _, raw := range []string{
		"", "/callback", "//app.example/cb", "http://app.example/cb",
		"https://*.example/cb", "https://a.example/cb#fragment",
		"https://user:pass@app.example/cb", "https://app.example:/cb",
		"https://app.example:bad/cb", "https://app.example/cb\nother",
		" https://app.example/cb", "javascript:alert(1)",
	} {
		if validRedirects([]string{raw}) {
			t.Errorf("unsafe redirect accepted: %q", raw)
		}
	}

	if validRedirects([]string{allowed[0], allowed[0]}) {
		t.Fatal("duplicate redirect accepted")
	}

	for _, key := range []string{"girdra", "google", "mcp", "Chores", "app:chores", "a", "a_b"} {
		if validKey(key) {
			t.Errorf("reserved or invalid key accepted: %q", key)
		}
	}
}

func TestConfigureApplicationRolesValidatesMappingsAndPreservesOptimisticVersion(t *testing.T) {
	ctx := context.Background()
	repo := &memory{values: map[string]Client{
		"chores": {
			ID: "app:chores", Key: "chores", Name: "Chores", Version: 1,
			ApplicationRoles: []string{"girdra-admin", "worker"},
			RoleMappings:     map[string]string{"admin": "girdra-admin"},
		},
	}}
	service := NewService(repo)

	updated, err := service.ConfigureRoles(ctx, "chores",
		[]string{"girdra-admin", "worker", "viewer"},
		map[string]string{"owner": "girdra-admin", "member": "worker", "reader": "none"},
		1)
	if err != nil || updated.Version != 2 || updated.RoleMappings["reader"] != "none" {
		t.Fatalf("configured application roles = %+v, %v", updated, err)
	}

	if _, err = service.ConfigureRoles(ctx, "chores", []string{"worker"},
		map[string]string{"member": "girdra-admin"}, 2); !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("removed mapped role = %v, want role-in-use error", err)
	}

	if _, err = service.ConfigureRoles(ctx, "chores", []string{"worker"},
		map[string]string{"member": "missing"}, 2); !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("unknown role mapping = %v, want role-in-use error", err)
	}
}

func TestConfigureRolesRefusesRemovingAnAssignedRole(t *testing.T) {
	repo := &memory{values: map[string]Client{
		"chores": {
			ID: "app:chores", Key: "chores", Name: "Chores", Version: 2,
			ApplicationRoles: []string{"worker"},
		},
	}}

	service := NewService(repo).WithRoleUsageReader(roleUsage{inUse: true})
	if _, err := service.ConfigureRoles(
		context.Background(),
		"chores",
		nil,
		map[string]string{},
		2,
	); !errors.Is(
		err,
		ErrRoleInUse,
	) {
		t.Fatalf("removed assigned role = %v, want role-in-use error", err)
	}
}

func TestConfigureCredentialGrantPolicyIsPerApplicationAndVersioned(t *testing.T) {
	repo := &memory{values: map[string]Client{
		"chores": {ID: "app:chores", Key: "chores", Name: "Chores", Version: 1},
	}}
	service := NewService(repo)

	configured, err := service.ConfigureCredentialGrantPolicy(context.Background(), "chores",
		CredentialGrantPolicy{
			MaxTTLSeconds:  3600,
			AllowedClaims:  []string{"apps", "roles"},
			AllowedRPIDs:   []string{"app.example.test"},
			AllowedScopes:  []string{"openid"},
			AllowedActions: []string{"credential.bind"},
		}, 1)
	if err != nil || configured.Version != 2 ||
		configured.CredentialGrantPolicy.MaxTTLSeconds != 3600 ||
		len(configured.CredentialGrantPolicy.AllowedClaims) != 2 ||
		configured.CredentialGrantPolicy.AllowedRPIDs[0] != "app.example.test" ||
		configured.CredentialGrantPolicy.AllowedScopes[0] != "openid" ||
		configured.CredentialGrantPolicy.AllowedActions[0] != "credential.bind" {
		t.Fatalf("configured policy = %+v, %v", configured, err)
	}

	if _, err = service.ConfigureCredentialGrantPolicy(context.Background(), "chores",
		CredentialGrantPolicy{MaxTTLSeconds: 1}, 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale policy update = %v, want conflict", err)
	}

	for _, invalid := range []CredentialGrantPolicy{
		{MaxTTLSeconds: -1},
		{MaxTTLSeconds: (1<<63-1)/int64(time.Second) + 1},
		{MaxTTLSeconds: 30, AllowedClaims: []string{"email"}},
		{MaxTTLSeconds: 30, AllowedClaims: []string{"roles", "roles"}},
		{MaxTTLSeconds: 30, AllowedRPIDs: []string{"https://app.example.test"}},
	} {
		if _, err = service.ConfigureCredentialGrantPolicy(
			context.Background(), "chores", invalid, 2,
		); !errors.Is(err, ErrInvalid) {
			t.Errorf("invalid policy %+v accepted: %v", invalid, err)
		}
	}
}
