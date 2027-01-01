package oidcclient

import (
	"slices"

	"go.girdra.dev/girdra/internal/actor"
)

const (
	roleOriginNone     = "none"
	roleOriginMapping  = "mapping"
	roleOriginOverride = "override"
)

type RoleResolution struct {
	Role   string `json:"role"`
	Origin string `json:"origin"`
}

// ResolveRole prefers an explicit member/application override, including an
// explicit empty value (no role), over the mapping for the Girdra role.
func ResolveRole(client Client, girdraRole actor.Role, overrides map[string]string) RoleResolution {
	if override, ok := overrides[client.Key]; ok {
		if override == "" || override == noApplicationRole {
			return RoleResolution{Origin: roleOriginOverride}
		}

		if slices.Contains(client.ApplicationRoles, override) {
			return RoleResolution{Role: override, Origin: roleOriginOverride}
		}

		return RoleResolution{Origin: roleOriginOverride}
	}

	mapped, ok := client.RoleMappings[string(girdraRole)]
	if !ok {
		return RoleResolution{Origin: roleOriginNone}
	}

	if mapped == "" || mapped == noApplicationRole {
		return RoleResolution{Origin: roleOriginMapping}
	}

	if !slices.Contains(client.ApplicationRoles, mapped) {
		return RoleResolution{Origin: roleOriginMapping}
	}

	return RoleResolution{Role: mapped, Origin: roleOriginMapping}
}

// CanAccess reports whether the actor may authenticate to an application.
// The owner is the only household role with an implicit grant; other roles
// require an explicit application key on the member record.
func CanAccess(role actor.Role, grantedApps []string, key string) bool {
	if !validKey(key) {
		return false
	}

	return role == actor.RoleOwner || slices.Contains(grantedApps, key)
}
