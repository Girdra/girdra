// Package actor carries the person behind a request, separately from the
// household (tenant) carried by ownerscope.
//
// The household is the data space of its owner: every stored document keeps
// the owner as OwnerID. The actor is who is connected (the owner or an
// invited member) and decides what that person may see or change.
package actor

import (
	"context"
	"errors"
	"strings"
)

// ErrNotInvited means that an address is not a member of the household.
var ErrNotInvited = errors.New("address is not invited in this household")

// Role is the household role of a person.
type Role string

const (
	// RoleOwner is the configured Google account that owns the household.
	RoleOwner Role = "owner"
	// RoleAdmin sees and changes everything, except the runtime settings.
	RoleAdmin Role = "admin"
	// RoleMember sees and changes what is shared with them.
	RoleMember Role = "member"
	// RoleReader only reads what is shared with them.
	RoleReader Role = "reader"
)

// InvitableRoles are the roles an invitation may give.
var InvitableRoles = []Role{RoleAdmin, RoleMember, RoleReader}

// ValidInvitableRole reports whether role can be given to an invited member.
func ValidInvitableRole(role Role) bool {
	for _, candidate := range InvitableRoles {
		if candidate == role {
			return true
		}
	}

	return false
}

// Actor is the authenticated person of a request.
type Actor struct {
	Email string
	// MemberID is empty for the owner, who has no member document.
	MemberID                 string
	Name                     string
	Picture                  string
	Role                     Role
	Apps                     []string
	ApplicationRoleOverrides map[string]string
}

// IsAdmin reports whether the actor manages the whole household.
func (a Actor) IsAdmin() bool { return a.Role == RoleOwner || a.Role == RoleAdmin }

// Owner returns the actor of the household owner.
func Owner(email, name, picture string) Actor {
	return Actor{
		Email: strings.ToLower(strings.TrimSpace(email)), Name: name, Picture: picture,
		Role: RoleOwner,
	}
}

type contextKey struct{}

// With returns ctx carrying the actor.
func With(ctx context.Context, value Actor) context.Context {
	return context.WithValue(ctx, contextKey{}, value)
}

// From returns the actor of ctx, if any.
func From(ctx context.Context) (Actor, bool) {
	value, ok := ctx.Value(contextKey{}).(Actor)

	return value, ok && value.Email != ""
}
