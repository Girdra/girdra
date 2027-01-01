package mongo

import (
	"strings"
	"testing"

	"go.girdra.dev/girdra/internal/settings"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSettingsRepositoryCreatesThenUpdatesSealedSettings(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	const secret = "local-development-only-session-secret-not-a-secret"

	repository := NewSettingsRepository(db)

	saved, err := repository.Save(
		ctx,
		settings.RuntimeSettings{AllowedGoogleEmail: "owner@example.com", SessionSecret: secret},
	)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Version != 1 {
		t.Fatalf("saved version = %d, want 1", saved.Version)
	}

	saved.AppDomain = "girdra.local"
	if _, err = repository.Save(ctx, saved); err != nil {
		t.Fatal(err)
	}

	reloaded, err := repository.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if reloaded.Version != 2 || reloaded.AppDomain != "girdra.local" || reloaded.SessionSecret != secret {
		t.Fatalf("reloaded settings = %+v", reloaded)
	}

	raw, err := db.DB.Collection("settings").FindOne(ctx, bson.M{"type": settings.TypeRuntime}).Raw()
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(raw.String(), secret) {
		t.Fatal("the session secret is stored in clear text")
	}
}
