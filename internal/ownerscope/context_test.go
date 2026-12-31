package ownerscope

import (
	"context"
	"errors"
	"testing"
)

func TestOwnerFromContextRequiresExplicitOwner(t *testing.T) {
	if _, err := OwnerFromContext(context.Background()); !errors.Is(err, ErrMissingOwner) {
		t.Fatalf("missing owner error = %v", err)
	}

	ctx := WithOwner(context.Background(), " owner@example.test ")

	owner, err := OwnerFromContext(ctx)
	if err != nil || owner != "owner@example.test" {
		t.Fatalf("owner = %q, error = %v", owner, err)
	}
}
