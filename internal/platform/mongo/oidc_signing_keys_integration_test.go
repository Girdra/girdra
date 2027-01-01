package mongo

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/NyeKo-ItL/jwt"
	"go.girdra.dev/girdra/internal/oidcprovider"
	"go.girdra.dev/girdra/internal/settings"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.uber.org/zap"
)

type oidcIntegrationClock struct{}

func (oidcIntegrationClock) Now() time.Time { return time.Now().UTC() }

type oidcIntegrationSettingsRepository struct{ value settings.RuntimeSettings }

func (r oidcIntegrationSettingsRepository) Get(context.Context) (settings.RuntimeSettings, error) {
	return r.value, nil
}

func (r oidcIntegrationSettingsRepository) Save(
	_ context.Context,
	value settings.RuntimeSettings,
) (settings.RuntimeSettings, error) {
	return value, nil
}

type oidcIntegrationSettingsBuilder struct{}

func (oidcIntegrationSettingsBuilder) Build(context.Context, settings.State) (any, error) {
	return nil, nil
}

func TestOIDCSigningKeyMongoIntegrationPersistsRotationAcrossInstances(t *testing.T) {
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

	db := client.Database(mongoIntegrationDatabaseName("girdra_oidc_keys_"))
	defer func() { _ = db.Drop(context.Background()) }()

	database := &Database{Client: client, DB: &safeDatabase{Database: db}}
	if err = database.ensureIndexes(ctx); err != nil {
		t.Fatalf("create Mongo indexes: %v", err)
	}

	//nolint:gosec // G101: synthetic settings required by the runtime validator in this integration test.
	runtime := settings.NewController(
		settings.NewService(oidcIntegrationSettingsRepository{value: settings.RuntimeSettings{
			GoogleClientID:                   "mongo-test-client",
			GoogleClientSecret:               "mongo-test-secret",
			GoogleRedirectURL:                "https://girdra.example/api/auth/callback",
			AllowedGoogleEmail:               "test@example.com",
			AppDomain:                        "girdra.example",
			SessionSecret:                    strings.Repeat("s", 32),
			ConnectorEncryptionSecret:        strings.Repeat("x", 32),
			ConnectorEncryptionSecretVersion: 1,
			Version:                          1,
		}}, oidcIntegrationClock{}),
		oidcIntegrationSettingsBuilder{}, zap.NewNop(), settings.EnvironmentDevelopment,
	)
	if err = runtime.Initialize(ctx); err != nil {
		t.Fatalf("initialize runtime settings: %v", err)
	}

	store1 := NewOIDCSigningKeyStore(database, runtime)
	store2 := NewOIDCSigningKeyStore(database, runtime)
	manager1 := oidcprovider.NewSigningKeyManager(store1)
	manager2 := oidcprovider.NewSigningKeyManager(store2)

	first, err := manager1.JWKS(ctx)
	if err != nil {
		t.Fatal(err)
	}

	restarted, err := manager2.JWKS(ctx)
	if err != nil {
		t.Fatal(err)
	}

	firstJSON, _ := json.Marshal(first)

	restartedJSON, _ := json.Marshal(restarted)
	if string(firstJSON) != string(restartedJSON) {
		t.Fatalf("separate instances published different signing keys: %s vs %s", firstJSON, restartedJSON)
	}

	firstKeys, err := manager1.PublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}

	currentID := firstKeys[0].Kid

	if _, err = db.Collection(oauthCollection).UpdateOne(
		ctx,
		bson.M{"_id": oidcSigningStateID, "kind": oidcSigningStateKind},
		bson.M{"$set": bson.M{"rotate_at": time.Now().UTC().Add(-time.Second)}},
	); err != nil {
		t.Fatal(err)
	}

	rotated, err := manager2.JWKS(ctx)
	if err != nil {
		t.Fatal(err)
	}

	rotatedKeys, err := manager2.PublicKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(rotatedKeys) != 2 || rotatedKeys[0].Kid == currentID {
		t.Fatalf("rotation did not publish new active and previous keys: %#v", rotatedKeys)
	}

	if _, err = manager1.Sign(ctx, map[string]string{"sub": "member-1"}); err != nil {
		t.Fatalf("restarted signer could not use shared active key: %v", err)
	}

	serialized, err := json.Marshal(rotated)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(serialized), `"d"`) ||
		strings.Contains(string(serialized), "encrypted_private_key") {
		t.Fatalf("JWKS exposed private key material: %s", serialized)
	}

	for _, key := range rotatedKeys {
		if key.Kty != jwt.KeyTypeOKP || key.Use != "sig" || key.Alg != "EdDSA" {
			t.Fatalf("unexpected public signing JWK metadata: %#v", key)
		}
	}
}
