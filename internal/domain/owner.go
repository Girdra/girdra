package domain

import (
	"context"

	"go.girdra.dev/girdra/internal/ownerscope"
)

// WithOwner returns a context scoped to the authenticated owner.
func WithOwner(ctx context.Context, owner string) context.Context {
	return ownerscope.WithOwner(ctx, owner)
}

// OwnerFromContext returns the authenticated owner associated with ctx.
func OwnerFromContext(ctx context.Context) (string, error) {
	return ownerscope.OwnerFromContext(ctx)
}
