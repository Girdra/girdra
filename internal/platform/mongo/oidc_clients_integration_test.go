package mongo

import (
	"errors"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/mcpauth"
	"go.girdra.dev/girdra/internal/oidcclient"
)

func TestOIDCClientRegistryKeepsMCPClientsSeparate(t *testing.T) {
	db, ctx, cleanup := migrationIntegrationDatabase(t)
	defer cleanup()

	if err := db.ensureIndexes(ctx); err != nil {
		t.Fatal(err)
	}

	// collMod (ensureSchemas) requires each collection namespace to exist.
	for collection := range collectionSchemas {
		exists, err := collectionExists(ctx, db.DB, collection)
		if err != nil {
			t.Fatalf("check schema collection %s: %v", collection, err)
		}

		if exists {
			continue
		}

		if err := db.DB.CreateCollection(ctx, collection); err != nil {
			t.Fatalf("create schema collection %s: %v", collection, err)
		}
	}

	if err := db.ensureSchemas(ctx); err != nil {
		t.Fatal(err)
	}

	apps := NewOIDCClientRepository(db)
	mcp := NewOAuthRepository(db)
	now := time.Now().UTC()

	application := oidcclient.Client{
		ID: "app:chores", Key: "chores", Name: "Chores",
		RedirectURIs: []string{"https://chores.example/cb"}, Version: 1, CreatedAt: now,
	}
	if err := apps.Create(ctx, application); err != nil {
		t.Fatal(err)
	}

	if err := mcp.CreateClient(ctx, mcpauth.Client{
		ID: "chores", Name: "Dynamic MCP client",
		RedirectURIs: []string{"https://mcp.example/cb"}, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := mcp.GetClient(ctx, application.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("OIDC client accepted by MCP: %v", err)
	}

	mcpClient, err := mcp.GetClient(ctx, "chores")
	if err != nil || mcpClient.Name != "Dynamic MCP client" {
		t.Fatalf("MCP client changed: %+v %v", mcpClient, err)
	}

	if _, err := apps.Get(ctx, "absent"); !errors.Is(err, oidcclient.ErrNotFound) {
		t.Fatalf("unknown application = %v", err)
	}

	if err := apps.Create(ctx, application); !errors.Is(err, oidcclient.ErrConflict) {
		t.Fatalf("duplicate key = %v", err)
	}

	application.Name = "New name"
	if _, err := apps.Save(ctx, application, 2); !errors.Is(err, oidcclient.ErrConflict) {
		t.Fatalf("stale version = %v", err)
	}

	archivedAt := now
	application.ArchivedAt = &archivedAt

	disabled, err := apps.Save(ctx, application, 1)
	if err != nil || disabled.ArchivedAt == nil || disabled.Version != 2 {
		t.Fatalf("disable = %+v %v", disabled, err)
	}

	if err := apps.Create(ctx, application); !errors.Is(err, oidcclient.ErrConflict) {
		t.Fatalf("disabled key reused: %v", err)
	}
}
