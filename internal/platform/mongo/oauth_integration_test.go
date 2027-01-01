package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/mcpauth"
)

func TestOAuthClientRevocationBlocksOldConcurrentGrantAndAllowsNewConsent(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repository := NewOAuthRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)

	client := mcpauth.Client{
		ID: "oauth-client-test", Name: "Claude",
		RedirectURIs: []string{"https://claude.example/callback"}, CreatedAt: now,
	}
	if err := repository.CreateClient(ctx, client); err != nil {
		t.Fatal(err)
	}

	makePair := func(generation uint64, family string) (mcpauth.Token, *mcpauth.Token) {
		access := mcpauth.Token{
			Hash: "access-" + family, ClientID: client.ID, Subject: "owner@example.com",
			Resource: "https://girdra.example/mcp", FamilyID: family, Kind: "access",
			Scopes:    []string{mcpauth.ScopeRead, mcpauth.ScopeOffline},
			CreatedAt: now, ExpiresAt: now.Add(time.Hour), GrantGeneration: generation,
		}
		refresh := access
		refresh.Hash = "refresh-" + family
		refresh.Kind = "refresh"
		refresh.ExpiresAt = now.Add(24 * time.Hour)

		return access, &refresh
	}

	oldAccess, oldRefresh := makePair(0, "family-before-revoke")
	if err := repository.CreateTokens(ctx, oldAccess, oldRefresh); err != nil {
		t.Fatal(err)
	}

	if err := repository.RevokeClient(ctx, "owner@example.com", client.ID, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	if _, err := repository.GetAccessToken(
		ctx,
		oldAccess.Hash,
		now.Add(2*time.Second),
	); !errors.Is(
		err,
		mcpauth.ErrInvalidGrant,
	) {
		t.Fatalf("revoked access token error = %v, want invalid_grant", err)
	}

	staleAccess, staleRefresh := makePair(0, "late-old-consent")
	if err := repository.CreateTokens(ctx, staleAccess, staleRefresh); !errors.Is(err, mcpauth.ErrInvalidGrant) {
		t.Fatalf("old authorization created tokens after revocation: %v", err)
	}

	generation, err := repository.CurrentGrantGeneration(ctx, "owner@example.com", client.ID)
	if err != nil || generation != 1 {
		t.Fatalf("grant generation = %d, err=%v; want 1", generation, err)
	}

	freshAccess, freshRefresh := makePair(generation, "family-after-new-consent")
	if err := repository.CreateTokens(ctx, freshAccess, freshRefresh); err != nil {
		t.Fatalf("new consent at generation %d failed: %v", generation, err)
	}

	clients, err := repository.ListAuthorizedClients(ctx, "owner@example.com", now.Add(2*time.Second))
	if err != nil || len(clients) != 1 || clients[0].ID != client.ID {
		t.Fatalf("authorized clients after re-consent = %+v, err=%v", clients, err)
	}
}

func TestOAuthRevocationCleanupPreservesNewConsentGeneration(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repository := NewOAuthRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)

	client := mcpauth.Client{
		ID: "oauth-cleanup-race", Name: "Claude",
		RedirectURIs: []string{"https://claude.example/callback"}, CreatedAt: now,
	}
	if err := repository.CreateClient(ctx, client); err != nil {
		t.Fatal(err)
	}

	makePair := func(generation uint64, family string) (mcpauth.Token, *mcpauth.Token) {
		access := mcpauth.Token{
			Hash: "access-" + family, ClientID: client.ID, Subject: "owner@example.com",
			Resource: "https://girdra.example/mcp", FamilyID: family, Kind: "access",
			Scopes:    []string{mcpauth.ScopeRead, mcpauth.ScopeOffline},
			CreatedAt: now, ExpiresAt: now.Add(time.Hour), GrantGeneration: generation,
		}
		refresh := access
		refresh.Hash = "refresh-" + family
		refresh.Kind = "refresh"
		refresh.ExpiresAt = now.Add(24 * time.Hour)

		return access, &refresh
	}

	oldAccess, oldRefresh := makePair(0, "old-consent")
	if err := repository.CreateTokens(ctx, oldAccess, oldRefresh); err != nil {
		t.Fatal(err)
	}

	// This is the race window: a fresh consent obtains the incremented generation
	// before the revocation cleanup scans and archives prior grants.
	revokeGeneration, err := repository.IncrementGrantGeneration(ctx, "owner@example.com", client.ID)
	if err != nil || revokeGeneration != 1 {
		t.Fatalf("revocation generation = %d, err=%v; want 1", revokeGeneration, err)
	}

	freshAccess, freshRefresh := makePair(revokeGeneration, "new-consent")
	if err := repository.CreateTokens(ctx, freshAccess, freshRefresh); err != nil {
		t.Fatal(err)
	}

	if err := repository.archiveClientGrantTokensBeforeGeneration(
		ctx, "owner@example.com", client.ID, revokeGeneration, now.Add(time.Second),
	); err != nil {
		t.Fatal(err)
	}

	if _, err := repository.GetAccessToken(ctx, freshAccess.Hash, now.Add(2*time.Second)); err != nil {
		t.Fatalf("new consent was invalidated by cleanup: %v", err)
	}

	if _, err := repository.GetAccessToken(
		ctx,
		oldAccess.Hash,
		now.Add(2*time.Second),
	); !errors.Is(
		err,
		mcpauth.ErrInvalidGrant,
	) {
		t.Fatalf("old consent remains active after cleanup: %v", err)
	}
}
