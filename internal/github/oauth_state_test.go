package github

import (
	"testing"
	"time"
)

func TestOAuthStateIsSignedAndBoundToNonce(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

	state, encoded, err := NewOAuthState("secret", "owner", "connector", "workspace", "/", now)
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := VerifyOAuthState(encoded, "secret", state.Nonce, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	if decoded.OwnerID != "owner" || decoded.ConnectorID != "connector" || decoded.Workspace != "workspace" {
		t.Fatalf("state = %#v", decoded)
	}

	if _, err = VerifyOAuthState(encoded, "secret", "wrong", now); err == nil {
		t.Fatal("state accepted with another nonce")
	}
}
