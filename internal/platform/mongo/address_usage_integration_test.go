package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/settings"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestAddressUsageCountsActiveDataOnly(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	now := time.Now().UTC()

	for collection, documents := range map[string][]any{
		authenticatorRecordsCollection: {passkeyCredentialDTO{ID: []byte("a")}, passkeyCredentialDTO{ID: []byte("b")}},
		accountPasswordLinksCollection: {
			accountLinkDTO{TokenHash: "valid", ExpiresAt: now.Add(time.Hour)},
			accountLinkDTO{TokenHash: "expired", ExpiresAt: now.Add(-time.Hour)},
		},
		oauthCollection: {
			oidcClientDTO{Kind: oauthKindOIDCClient, Key: "active"},
			oidcClientDTO{Kind: oauthKindOIDCClient, Key: "archived", ArchivedAt: &now},
			bson.M{"kind": "client"},
		},
		"connectors": {
			connectorDocument{ID: "app", Provider: "github", Config: map[string]string{"callbackUrl": "https://a.example/x"}},
			connectorDocument{ID: "blank", Provider: "github", Config: map[string]string{"callbackUrl": ""}},
			connectorDocument{
				ID: "archived", Provider: "github", ArchivedAt: &now,
				Config: map[string]string{"callbackUrl": "https://a.example/x"},
			},
		},
		calendarFeedsCollection:      {calendarFeedDTO{UserID: "a", TokenHash: "hash"}, calendarFeedDTO{UserID: "b"}},
		"notification_subscriptions": {pushSubscriptionDTO{ID: "a"}, pushSubscriptionDTO{ID: "b", RevokedAt: &now}},
	} {
		if _, err := db.DB.Collection(collection).InsertMany(ctx, documents); err != nil {
			t.Fatal(err)
		}
	}

	usage, err := NewAddressUsageRepository(db).Count(ctx, now)
	if err != nil {
		t.Fatal(err)
	}

	if want := (AddressUsage{
		Passkeys: 2, PasswordLinks: 1, Applications: 1, GitHubConnectors: 1, CalendarFeeds: 1, PushSubscriptions: 1,
	}); usage != want {
		t.Fatalf("usage = %+v, want %+v", usage, want)
	}
}

func TestSettingsRepositoryRefusesAStaleVersion(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	repository := NewSettingsRepository(db)

	stale, err := repository.Save(ctx, settings.RuntimeSettings{AppDomain: "girdra.example"})
	if err != nil {
		t.Fatal(err)
	}

	concurrent := stale
	concurrent.SMTPHost = "smtp.example.com"

	if _, err = repository.Save(ctx, concurrent); err != nil {
		t.Fatal(err)
	}

	stale.AppDomain = "new.example"
	if _, err = repository.Save(ctx, stale); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale save = %v", err)
	}

	if value, getErr := repository.Get(ctx); getErr != nil || value.SMTPHost != "smtp.example.com" ||
		value.AppDomain != "girdra.example" {
		t.Fatalf("stored = %q, %q, %v", value.SMTPHost, value.AppDomain, getErr)
	}
}
