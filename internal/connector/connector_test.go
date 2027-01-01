package connector

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type repository struct {
	value Connector
}

func (r *repository) Get(_ context.Context, owner, id string) (Connector, error) {
	if r.value.OwnerID != owner || r.value.ID != id {
		return Connector{}, domain.ErrNotFound
	}

	return r.value, nil
}

func (r *repository) List(_ context.Context, owner, workspace string, archived bool) ([]Connector, error) {
	if r.value.OwnerID != owner || (workspace != "" && r.value.Workspace != workspace) {
		return []Connector{}, nil
	}

	if archived && r.value.ArchivedAt == nil {
		return []Connector{}, nil
	}

	return []Connector{r.value}, nil
}

func (r *repository) Create(_ context.Context, value Connector) error {
	r.value = value

	return nil
}

func (r *repository) Save(_ context.Context, value Connector, expected uint64) error {
	if r.value.Version != expected {
		return domain.ErrConflict
	}

	r.value = value

	return nil
}

type clock struct{ now time.Time }

func (c clock) Now() time.Time { return c.now }

func TestNewConnectorIsPendingAndCopiesSecrets(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	secrets := map[string]string{"refreshToken": "secret"}

	value, err := New(
		"owner",
		"workspace",
		"github",
		"github",
		ScopeWorkspace,
		map[string]string{"installationId": "42"},
		secrets,
		now,
	)
	if err != nil {
		t.Fatal(err)
	}

	if value.Status != StatusPending || value.Version != 1 {
		t.Fatalf("connector metadata = %#v", value)
	}

	secrets["refreshToken"] = "changed"

	if value.Secrets["refreshToken"] != "secret" {
		t.Fatal("connector retained caller's secret map")
	}
}

func TestPublicConfigIncludesManifestNavigationWithoutSecrets(t *testing.T) {
	value := Connector{Provider: ProviderGitHub, Config: map[string]string{
		"installUrl": "https://github.test/install", "manifestVersion": "1",
		"manifestPending": "true", "appSettingsUrl": "https://github.test/settings",
		"clientSecret": "secret", "privateKey": "private", "webhookSecret": "hook",
	}}

	public := value.PublicConfig()
	for _, key := range []string{"installUrl", "manifestVersion", "manifestPending", "appSettingsUrl"} {
		if public[key] != value.Config[key] {
			t.Errorf("%s missing from public config", key)
		}
	}

	for _, key := range []string{"clientSecret", "privateKey", "webhookSecret"} {
		if _, ok := public[key]; ok {
			t.Errorf("secret %s exposed", key)
		}
	}
}

func TestServiceUpdatePreservesStatusWhenOmitted(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	repo := &repository{}
	service := NewService(repo, clock{now: now})

	value, err := service.Create(
		context.Background(),
		"owner",
		"",
		"github",
		"github",
		ScopeUser,
		nil,
		map[string]string{"token": "secret"},
	)
	if err != nil {
		t.Fatal(err)
	}

	value.Status = StatusActive
	repo.value = value

	updated, err := service.Update(
		context.Background(),
		"owner",
		value.ID,
		value.Version,
		"",
		"github",
		"github",
		ScopeUser,
		"",
		map[string]string{"repository": "Acme/girdra"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if updated.Status != StatusActive {
		t.Fatalf("status = %q, want active", updated.Status)
	}

	if updated.Secrets["token"] != "secret" {
		t.Fatal("omitting secrets replaced stored credentials")
	}
}

func TestServiceArchiveUsesOptimisticVersion(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	repo := &repository{}
	service := NewService(repo, clock{now: now})

	value, err := service.Create(
		context.Background(),
		"owner",
		"",
		"github",
		"github",
		ScopeUser,
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.Archive(
		context.Background(),
		"owner",
		value.ID,
		value.Version+1,
		false,
	); !errors.Is(
		err,
		ErrConflict,
	) {
		t.Fatalf("archive error = %v, want conflict", err)
	}
}

func TestServiceEncryptsSecretsBeforePersistence(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	repo := &repository{}
	service := NewServiceWithSecretBox(
		repo,
		clock{now: now},
		NewSecretBox(func() string {
			return "01234567890123456789012345678901"
		}),
	)

	value, err := service.Create(
		context.Background(),
		"owner",
		"",
		"github",
		"github",
		ScopeUser,
		nil,
		map[string]string{"accessToken": "secret"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if repo.value.Secrets["accessToken"] == "secret" {
		t.Fatal("secret was persisted in plaintext")
	}

	if value.Secrets["accessToken"] != "secret" {
		t.Fatalf("returned secret = %q", value.Secrets["accessToken"])
	}

	loaded, err := service.Get(context.Background(), "owner", value.ID)
	if err != nil {
		t.Fatal(err)
	}

	if loaded.Secrets["accessToken"] != "secret" {
		t.Fatalf("loaded secret = %q", loaded.Secrets["accessToken"])
	}
}

func TestServiceUpdateMergesProviderConfigAndSecrets(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	repo := &repository{}
	service := NewService(repo, clock{now: now})

	value, err := service.Create(
		context.Background(),
		"owner",
		"",
		"github",
		"github",
		ScopeUser,
		map[string]string{
			"appId": "1", "clientId": "client",
			"callbackUrl":    "https://girdra.example/api/github/callback",
			"installationId": "42", "accountLogin": "owner",
			"repositories":             "owner/girdra",
			"repositoryStatusMappings": `{"owner/girdra":{"open":"default:todo","closed":"default:done"}}`,
		},
		map[string]string{"accessToken": "token", "webhookSecret": "webhook"},
	)
	if err != nil {
		t.Fatal(err)
	}

	updated, err := service.UpdateProvider(
		context.Background(),
		"owner",
		value.ID,
		value.Version,
		"",
		"github",
		"github",
		ScopeUser,
		StatusActive,
		map[string]string{"clientId": "new-client"},
		map[string]string{"clientSecret": "new-secret"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if updated.Config["installationId"] != "42" || updated.Secrets["accessToken"] != "token" ||
		updated.Secrets["webhookSecret"] != "webhook" ||
		updated.Secrets["clientSecret"] != "new-secret" {
		t.Fatalf("provider data was lost: config=%#v secrets=%#v", updated.Config, updated.Secrets)
	}

	genericUpdate, err := service.Update(
		context.Background(), "owner", value.ID, updated.Version, "", "github", "github",
		ScopeUser, StatusActive,
		map[string]string{"repositoryStatusMappings": `{"owner/girdra":{"open":"forged"}}`}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if genericUpdate.Config["repositoryStatusMappings"] != updated.Config["repositoryStatusMappings"] {
		t.Fatalf("generic update changed provider-managed status mappings: %#v", genericUpdate.Config)
	}
}

func TestManifestUpdatePersistsPEMAsEncryptedPrivateKeySecret(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	repo := &repository{}
	service := NewServiceWithSecretBox(repo, clock{now: now}, NewSecretBox(func() string {
		return "01234567890123456789012345678901"
	}))

	created, err := service.Create(context.Background(), "owner", "", "github", "github", ScopeUser,
		map[string]string{"manifestPending": "true"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	const pem = "-----BEGIN PRIVATE KEY-----\\nkey\\n-----END PRIVATE KEY-----\\n"

	updated, err := service.UpdateProvider(context.Background(), "owner", created.ID, created.Version,
		"", "github", "github", ScopeUser, StatusPending,
		map[string]string{"installUrl": "https://github.test/install"}, map[string]string{"privateKey": pem})
	if err != nil {
		t.Fatal(err)
	}

	if stored := repo.value.Secrets["privateKey"]; stored == pem || !strings.HasPrefix(stored, "v1:") {
		t.Fatalf("privateKey was not encrypted before persistence: %q", stored)
	}

	if updated.Secrets["privateKey"] != pem {
		t.Fatal("returned connector lost the manifest PEM")
	}
}

func TestServiceUpdateCannotChangeConnectorIdentityOrActivateIt(t *testing.T) {
	service := NewService(&repository{}, clock{now: time.Now().UTC()})

	value, err := service.Create(
		context.Background(),
		"owner",
		"",
		"test",
		"test",
		ScopeUser,
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = service.Update(
		context.Background(),
		"owner",
		value.ID,
		value.Version,
		"",
		"other",
		"other",
		ScopeUser,
		StatusActive,
		nil,
		nil,
	); !errors.Is(err, ErrInvalid) {
		t.Fatalf("identity update error = %v, want invalid", err)
	}
}

func TestServiceReencryptsAllCredentialsWithCurrentKey(t *testing.T) {
	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	keys := []SecretKey{{Version: 1, Value: "old-key-012345678901234567890123456"}}
	repo := &repository{}
	service := NewServiceWithSecretBox(repo, clock{now: now}, NewVersionedSecretBox(func() []SecretKey {
		return keys
	}))

	value, err := service.Create(
		context.Background(),
		"owner",
		"",
		"test",
		"test",
		ScopeUser,
		nil,
		map[string]string{"token": "secret"},
	)
	if err != nil {
		t.Fatal(err)
	}

	keys = []SecretKey{
		{Version: 2, Value: "new-key-012345678901234567890123456"},
		{Version: 1, Value: "old-key-012345678901234567890123456"},
	}

	count, err := service.Reencrypt(context.Background(), "owner", "")
	if err != nil || count != 1 {
		t.Fatalf("reencrypt count=%d err=%v", count, err)
	}

	if !strings.HasPrefix(repo.value.Secrets["token"], "v1:2:") {
		t.Fatalf("stored secret was not rotated: %q", repo.value.Secrets["token"])
	}

	loaded, err := service.Get(context.Background(), "owner", value.ID)
	if err != nil || loaded.Secrets["token"] != "secret" {
		t.Fatalf("rotated secret = %#v err=%v", loaded.Secrets, err)
	}
}
