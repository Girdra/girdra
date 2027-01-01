package mongo

import (
	"errors"
	"sync"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/settings"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestAccountRepository(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	const email = "owner@example.com"

	repository := NewAccountRepository(db)
	now := time.Now().UTC().Truncate(time.Millisecond)

	if _, err := repository.Get(ctx, email); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing account: %v", err)
	}

	value := account.Account{Email: email, PasswordHash: "one", PasswordChangedAt: now, CreatedAt: now}
	if err := repository.Create(ctx, value); err != nil {
		t.Fatal(err)
	}

	if err := repository.Create(ctx, value); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second creation: %v", err)
	}

	if err := repository.ReplacePasswordHash(ctx, email, "stale", "two"); err != nil {
		t.Fatal(err)
	}

	stored, err := repository.Get(ctx, email)
	if err != nil || stored != value {
		t.Fatalf("stored = %+v, %v", stored, err)
	}

	link := func(hash string, expires time.Time) account.Link {
		return account.Link{
			TokenHash: hash, Email: email, Purpose: account.PurposeRecovery, CreatedAt: now, ExpiresAt: expires,
		}
	}

	for _, step := range []struct {
		value   account.Link
		replace bool
	}{
		{link("replaced", now.Add(time.Hour)), true},
		{link("first", now.Add(time.Hour)), true},
		{link("second", now.Add(time.Hour)), false},
		{link("expired", now), false},
	} {
		if err = repository.CreateLink(ctx, step.value, step.replace); err != nil {
			t.Fatal(err)
		}
	}

	for hash, valid := range map[string]bool{"replaced": false, "first": true, "second": true, "expired": false} {
		if _, err = repository.FindLink(ctx, hash, now); (err == nil) != valid {
			t.Errorf("link %s: %v", hash, err)
		}
	}

	redeemed := redeemConcurrently(t, repository, "first", now)
	if redeemed != 1 {
		t.Fatalf("the link was used %d times", redeemed)
	}

	if stored, err = repository.Get(ctx, email); err != nil || stored.PasswordHash != "new" ||
		!stored.CreatedAt.Equal(now) {
		t.Fatalf("stored = %+v, %v", stored, err)
	}

	if _, err = repository.FindLink(ctx, "second", now); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a new password must drop the other links: %v", err)
	}

	if err = repository.CreateLink(ctx, link("last", now.Add(time.Hour)), true); err != nil {
		t.Fatal(err)
	}

	if err = repository.Delete(ctx, email); err != nil {
		t.Fatal(err)
	}

	if _, err = repository.Get(ctx, email); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}

	if _, err = repository.FindLink(ctx, "last", now); !errors.Is(err, domain.ErrNotFound) {
		t.Fatal(err)
	}
}

func redeemConcurrently(t *testing.T, repository *AccountRepository, hash string, now time.Time) int {
	t.Helper()

	var (
		group     sync.WaitGroup
		mu        sync.Mutex
		succeeded int
	)

	for range 4 {
		group.Go(func() {
			_, err := repository.RedeemLink(t.Context(), hash, "new", now)

			mu.Lock()
			defer mu.Unlock()

			switch {
			case err == nil:
				succeeded++
			case !errors.Is(err, domain.ErrNotFound):
				t.Errorf("redeem: %v", err)
			}
		})
	}

	group.Wait()

	return succeeded
}

func TestSettingsKeepExistingGoogleConfiguration(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repository := NewSettingsRepository(db)
	value := settings.RuntimeSettings{
		GoogleClientID: "client", GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com", SessionSecret: "a secret long enough for secure sessions",
		AppDomain: "girdra.example",
	}

	saved, err := repository.Save(ctx, value)
	if err != nil {
		t.Fatal(err)
	}

	count, err := db.DB.Collection("settings").CountDocuments(ctx, bson.M{"oidc_issuer": bson.M{"$exists": true}})
	if err != nil || count != 0 {
		t.Fatalf("documents with an issuer = %d, %v", count, err)
	}

	loaded, err := repository.Get(ctx)
	if err != nil || !loaded.OIDCEnabled() || loaded.EffectiveOIDCIssuer() != settings.GoogleIssuer {
		t.Fatalf("loaded = %+v, %v", loaded, err)
	}

	if err = settings.Validate(settings.EnvironmentProduction, loaded); err != nil {
		t.Fatalf("an existing configuration is refused: %v", err)
	}

	saved.OIDCIssuer = "https://id.example"
	if _, err = repository.Save(ctx, saved); err != nil {
		t.Fatal(err)
	}

	if loaded, err = repository.Get(ctx); err != nil || loaded.OIDCIssuer != "https://id.example" {
		t.Fatalf("issuer = %q, %v", loaded.OIDCIssuer, err)
	}
}
