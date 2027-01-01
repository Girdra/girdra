package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/auth"
)

func TestRefreshTokenRepositoryPersistsRotationState(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repository := NewRefreshTokenRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)

	record := auth.RefreshTokenRecord{
		ID:         "refresh-test-id",
		FamilyID:   "refresh-test-family",
		UserEmail:  "owner@example.com",
		TokenHash:  "refresh-test-hash",
		IssuedAt:   now,
		LastUsedAt: now,
		ExpiresAt:  now.Add(90 * 24 * time.Hour),
	}
	if err := repository.Create(ctx, record); err != nil {
		t.Fatal(err)
	}

	stored, err := repository.FindByHash(ctx, record.TokenHash)
	if err != nil || stored.ID != record.ID || stored.RevokedAt != nil {
		t.Fatalf("initial token = %#v, err=%v", stored, err)
	}

	consumedAt := now.Add(time.Minute)
	if err := repository.Consume(ctx, stored, consumedAt); err != nil {
		t.Fatal(err)
	}

	if err := repository.Consume(ctx, stored, consumedAt.Add(time.Second)); !errors.Is(
		err,
		domain.ErrConflict,
	) {
		t.Fatalf("second consume error = %v, want conflict", err)
	}

	rotated, err := repository.FindByHash(ctx, record.TokenHash)
	if err != nil || rotated.RevokedAt == nil ||
		!rotated.RevokedAt.Equal(consumedAt) ||
		!rotated.LastUsedAt.Equal(consumedAt) {
		t.Fatalf("consumed token = %#v, err=%v", rotated, err)
	}
}

func TestRefreshTokenRepositoryRevocationVersionsCoverLateTokenCreation(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repository := NewRefreshTokenRepository(db)

	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := repository.RevokeFamily(ctx, "revoked-family", now); err != nil {
		t.Fatal(err)
	}

	familyToken := auth.RefreshTokenRecord{
		ID:         "late-family-token",
		FamilyID:   "revoked-family",
		UserEmail:  "family@example.com",
		TokenHash:  "late-family-hash",
		IssuedAt:   now.Add(time.Second),
		LastUsedAt: now.Add(time.Second),
		ExpiresAt:  now.Add(90 * 24 * time.Hour),
	}
	if err := repository.Create(ctx, familyToken); err != nil {
		t.Fatal(err)
	}

	revokedFamilyToken, err := repository.FindByHash(ctx, familyToken.TokenHash)
	if err != nil || revokedFamilyToken.RevokedAt == nil {
		t.Fatalf("late family token = %#v, err=%v; want revoked", revokedFamilyToken, err)
	}

	revokedAt := now.Add(2 * time.Second)
	if err := repository.RevokeAll(ctx, "owner@example.com", revokedAt); err != nil {
		t.Fatal(err)
	}

	oldGeneration := uint64(0)

	recordAfterRevocation := auth.RefreshTokenRecord{
		ID:             "refresh-record-2",
		FamilyID:       "new-family",
		UserEmail:      "owner@example.com",
		TokenHash:      "hash-2",
		AuthGeneration: &oldGeneration,
		IssuedAt:       now.Add(time.Second),
		LastUsedAt:     now.Add(time.Second),
		ExpiresAt:      now.Add(90 * 24 * time.Hour),
	}
	if err := repository.Create(ctx, recordAfterRevocation); err != nil {
		t.Fatal(err)
	}

	revokedUserToken, err := repository.FindByHash(ctx, recordAfterRevocation.TokenHash)
	if err != nil || revokedUserToken.RevokedAt == nil {
		t.Fatalf("late user token = %#v, err=%v; want revoked", revokedUserToken, err)
	}

	newLogin := auth.RefreshTokenRecord{
		ID:         "refresh-record-3",
		FamilyID:   "new-login-family",
		UserEmail:  "owner@example.com",
		TokenHash:  "hash-3",
		IssuedAt:   now.Add(3 * time.Second),
		LastUsedAt: now.Add(3 * time.Second),
		ExpiresAt:  now.Add(90 * 24 * time.Hour),
	}
	if err := repository.Create(ctx, newLogin); err != nil {
		t.Fatal(err)
	}

	activeLogin, err := repository.FindByHash(ctx, newLogin.TokenHash)
	if err != nil || activeLogin.RevokedAt != nil ||
		activeLogin.AuthGeneration == nil || *activeLogin.AuthGeneration != 1 {
		t.Fatalf("new login token = %#v, err=%v; want generation 1 and active", activeLogin, err)
	}

	sessions, err := repository.ListActiveSessions(ctx, "owner@example.com", now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	if len(sessions) != 1 || sessions[0].FamilyID != newLogin.FamilyID {
		t.Fatalf("active sessions after revocation = %+v, want only new family %q", sessions, newLogin.FamilyID)
	}
}
