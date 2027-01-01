package mongo

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestOIDCProviderMongoIntegrationConsumesAndRotatesAtomically(t *testing.T) {
	uri := mongoIntegrationURI(t)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("connect configured MongoDB: %v", err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()

	if err = client.Ping(ctx, nil); err != nil {
		t.Fatalf("configured MongoDB is inaccessible: %v", err)
	}

	db := client.Database(mongoIntegrationDatabaseName("girdra_oidc_"))
	defer func() { _ = db.Drop(context.Background()) }()

	database := &Database{Client: client, DB: &safeDatabase{Database: db}}
	if err = database.ensureIndexes(ctx); err != nil {
		t.Fatalf("create Mongo indexes: %v", err)
	}

	repository := NewOIDCProviderRepository(database)
	now := time.Now().UTC()

	code := oidcprovider.AuthorizationCode{
		Hash: "code-hash", ClientKey: "chores", RedirectURI: "https://chores.test/cb",
		Challenge: "challenge", Nonce: "nonce", Subject: "member-1",
		Email: "member@example.test", Scopes: []string{"openid"},
		CreatedAt: now, ExpiresAt: now.Add(time.Minute),
	}
	if err = repository.CreateCode(ctx, code); err != nil {
		t.Fatal(err)
	}

	if _, err = repository.ConsumeCode(ctx, code.Hash, now); err != nil {
		t.Fatal(err)
	}

	if _, err = repository.ConsumeCode(ctx, code.Hash, now); !errors.Is(err, oidcprovider.ErrInvalidGrant) {
		t.Fatalf("code replay error = %v", err)
	}

	session := oidcprovider.Session{
		ID: uuid.NewV7().String(), ClientKey: "chores", Subject: "member-1",
		Email: "member@example.test", Device: "mobile",
		Scopes:    []string{"openid", "offline_access"},
		CreatedAt: now,
		ExpiresAt: now.Add(90 * 24 * time.Hour), LastUsedAt: now,
	}
	if err = repository.CreateSession(ctx, session, "refresh-hash-1"); err != nil {
		t.Fatal(err)
	}

	active, err := repository.ListSessions(ctx, session.Email, now)
	if err != nil || len(active) != 1 || active[0].Device != "mobile" {
		t.Fatalf("active OIDC sessions = %+v err=%v", active, err)
	}

	if _, err = repository.RotateRefresh(ctx, "refresh-hash-1", "refresh-hash-2", now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	if _, err = repository.RotateRefresh(
		ctx,
		"refresh-hash-1",
		"refresh-hash-3",
		now.Add(2*time.Second),
	); !errors.Is(
		err,
		oidcprovider.ErrRefreshReuse,
	) {
		t.Fatalf("refresh reuse error = %v", err)
	}

	stored, err := repository.GetSession(ctx, session.ID)
	if err != nil || stored.RevokedAt == nil {
		t.Fatalf("reused refresh family not revoked: session=%+v err=%v", stored, err)
	}

	if err = repository.RevokeMemberApplication(
		ctx,
		"member@example.test",
		"chores",
		now.Add(3*time.Second),
	); err != nil {
		t.Fatal(err)
	}

	event := oidcprovider.Revocation{
		EventID: uuid.NewV7().String(), ClientKey: "chores", Subject: "member-1",
		GrantID: "credential-1", Kind: oidcprovider.RevocationCredential,
		IssuedAt: now.Add(4 * time.Second), IdempotencyKey: "credential-revoke-once",
	}

	storedEvent, err := repository.AppendRevocation(ctx, event)
	if err != nil {
		t.Fatalf("persist revocation event: %v", err)
	}

	retryEvent := event
	retryEvent.EventID = uuid.NewV7().String()

	replayed, err := repository.AppendRevocation(ctx, retryEvent)
	if err != nil || replayed.EventID != storedEvent.EventID ||
		replayed.Sequence != storedEvent.Sequence {
		t.Fatalf("idempotent append = %+v err=%v, want %+v", replayed, err, storedEvent)
	}

	events, cursor, err := repository.ListRevocations(ctx, "chores", "member-1", 0, 10)
	if err != nil || len(events) != 1 || events[0].EventID != storedEvent.EventID ||
		cursor != storedEvent.Sequence || events[0].Version != storedEvent.Sequence {
		t.Fatalf("scoped revocation feed=%+v cursor=%d err=%v", events, cursor, err)
	}

	if events, cursor, err = repository.ListRevocations(ctx, "other", "member-1", 0, 10); err != nil ||
		len(events) != 0 || cursor != 0 {
		t.Fatalf("cross-app revocation feed=%+v cursor=%d err=%v", events, cursor, err)
	}

	if err = repository.AcknowledgeRevocation(ctx, "chores", "member-1", storedEvent.EventID, now); err != nil {
		t.Fatalf("acknowledge event: %v", err)
	}

	if err = repository.AcknowledgeRevocation(ctx, "chores", "member-1", storedEvent.EventID, now); err != nil {
		t.Fatalf("repeat acknowledgement: %v", err)
	}

	if err = repository.AcknowledgeRevocation(
		ctx,
		"other",
		"member-1",
		storedEvent.EventID,
		now,
	); !errors.Is(
		err,
		domain.ErrNotFound,
	) {
		t.Fatalf("cross-app acknowledgement = %v", err)
	}
}
