// Package ownerscope carries the authenticated organization owner through
// application and persistence calls.
package ownerscope

import (
	"context"
	"errors"
	"strings"
)

type contextKey struct{}

var ErrMissingOwner = errors.New("organization owner is required")

func WithOwner(ctx context.Context, owner string) context.Context {
	return context.WithValue(ctx, contextKey{}, strings.TrimSpace(owner))
}

func OwnerFromContext(ctx context.Context) (string, error) {
	owner, _ := ctx.Value(contextKey{}).(string)
	if owner == "" {
		return "", ErrMissingOwner
	}

	return owner, nil
}
