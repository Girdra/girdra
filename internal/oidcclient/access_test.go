package oidcclient_test

import (
	"testing"

	"go.girdra.dev/girdra/internal/actor"
	"go.girdra.dev/girdra/internal/oidcclient"
)

func TestCanAccessRequiresAnExplicitGrantExceptForOwner(t *testing.T) {
	tests := []struct {
		name   string
		role   actor.Role
		grants []string
		key    string
		want   bool
	}{
		{name: "owner has every registered app", role: actor.RoleOwner, key: "chores", want: true},
		{name: "member denied by default", role: actor.RoleMember, key: "chores", want: false},
		{name: "reader denied by default", role: actor.RoleReader, key: "chores", want: false},
		{name: "admin still needs app grant", role: actor.RoleAdmin, key: "chores", want: false},
		{name: "explicit grant", role: actor.RoleMember, grants: []string{"chores"}, key: "chores", want: true},
		{
			name:   "other app grant does not transfer",
			role:   actor.RoleMember,
			grants: []string{"chores"},
			key:    "girdra",
			want:   false,
		},
		{name: "invalid key rejected", role: actor.RoleOwner, key: "invalid key", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := oidcclient.CanAccess(test.role, test.grants, test.key); got != test.want {
				t.Fatalf("CanAccess(%q, %v, %q) = %t, want %t",
					test.role, test.grants, test.key, got, test.want)
			}
		})
	}
}

func TestResolveRolePrioritizesExplicitMemberOverrides(t *testing.T) {
	client := oidcclient.Client{
		Key: "chores", ApplicationRoles: []string{"administrator", "contributor"},
		RoleMappings: map[string]string{
			"admin":  "administrator",
			"member": "contributor", "reader": "none",
		},
	}

	cases := []struct {
		name      string
		role      actor.Role
		overrides map[string]string
		wantRole  string
		wantFrom  string
	}{
		{name: "Girdra mapping", role: actor.RoleMember, wantRole: "contributor", wantFrom: "mapping"},
		{
			name: "specific role overrides mapping", role: actor.RoleMember,
			overrides: map[string]string{"chores": "administrator"},
			wantRole:  "administrator", wantFrom: "override",
		},
		{
			name: "explicit no role overrides mapping", role: actor.RoleMember,
			overrides: map[string]string{"chores": ""},
			wantFrom:  "override",
		},
		{name: "none mapping", role: actor.RoleReader, wantFrom: "mapping"},
		{name: "missing mapping", role: actor.RoleOwner, wantFrom: "none"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := oidcclient.ResolveRole(client, test.role, test.overrides)
			if got.Role != test.wantRole || got.Origin != test.wantFrom {
				t.Fatalf("resolution = %+v, want role %q from %q", got, test.wantRole, test.wantFrom)
			}
		})
	}
}
