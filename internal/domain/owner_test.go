package domain

import (
	"context"
	"testing"
)

func TestOwnerFromContext(t *testing.T) {
	ctx := WithOwner(context.Background(), "user@example.com")

	owner, err := OwnerFromContext(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if owner != "user@example.com" {
		t.Fatalf("owner = %q, want user@example.com", owner)
	}
}

func TestOwnerFromContextRequiresOwner(t *testing.T) {
	if _, err := OwnerFromContext(context.Background()); err == nil {
		t.Fatal("expected missing owner error")
	}
}
