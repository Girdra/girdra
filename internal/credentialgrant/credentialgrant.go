// Package credentialgrant defines the short-lived, user-confirmed request
// handoff used before an OIDC application binds its own WebAuthn credential.
package credentialgrant

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalid  = errors.New("invalid credential grant")
	ErrConflict = errors.New("credential grant request already consumed")
	ErrNotFound = errors.New("credential grant request not found")
)

const RequestLifetime = 5 * time.Minute

type Request struct {
	ID                   string
	ClientKey            string
	Subject              string
	Email                string
	SessionID            string
	RequestedClaims      []string
	RequestedScopes      []string
	RequestedActions     []string
	RequestedTTLSeconds  int64
	AllowedTTLSeconds    int64
	CredentialID         string
	CredentialThumbprint string
	RPID                 string
	RedirectURI          string
	State                string
	PolicyVersion        uint64
	CreatedAt            time.Time
	ExpiresAt            time.Time
	ApprovalCodeHash     string
	ApprovedAt           *time.Time
	ApprovalConsumedAt   *time.Time
	DeniedAt             *time.Time
}

type Repository interface {
	CreateRequest(context.Context, Request) error
	GetRequest(context.Context, string) (Request, error)
	ApproveRequest(context.Context, string, string, time.Time) (Request, error)
	DenyRequest(context.Context, string, time.Time) error
	ConsumeApproval(context.Context, string, time.Time) (Request, error)
}
