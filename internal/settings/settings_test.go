package settings

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"
)

type repositoryStub struct {
	mu    sync.Mutex
	value RuntimeSettings
	err   error
}

func (r *repositoryStub) Get(context.Context) (RuntimeSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.value, r.err
}

func (r *repositoryStub) Save(
	_ context.Context,
	value RuntimeSettings,
) (RuntimeSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.err != nil && !errors.Is(r.err, domain.ErrNotFound) {
		return RuntimeSettings{}, r.err
	}

	switch {
	case value.Version == 0:
		value.Version = 1
	case r.value.Version != value.Version:
		return RuntimeSettings{}, domain.ErrConflict
	default:
		value.Version++
	}

	r.value = value
	r.err = nil

	return value, nil
}

type clockStub struct{}

func (clockStub) Now() time.Time {
	return time.Date(2026, 7, 27, 12, 0, 0, 0, time.FixedZone("test", 3600))
}

func validSettings() RuntimeSettings {
	return RuntimeSettings{
		GoogleClientID:     "client",
		GoogleClientSecret: "secret",
		GoogleRedirectURL:  "https://girdra.example/api/auth/callback",
		AllowedGoogleEmail: "owner@example.com",
		SessionSecret:      "01234567890123456789012345678901",
		AppDomain:          "girdra.example",
		Version:            1,
		UpdatedAt:          clockStub{}.Now().UTC(),
	}
}

func TestValidateProductionSettings(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*RuntimeSettings)
	}{{"auth disabled", func(v *RuntimeSettings) { v.AuthDisabled = true }}, {"HTTP redirect", func(v *RuntimeSettings) { v.GoogleRedirectURL = "http://girdra.example/callback" }}, {"different host", func(v *RuntimeSettings) { v.GoogleRedirectURL = "https://evil.example/callback" }}, {"short session", func(v *RuntimeSettings) { v.SessionSecret = "short" }}, {"missing client", func(v *RuntimeSettings) { v.GoogleClientID = "" }}} {
		t.Run(test.name, func(t *testing.T) {
			v := validSettings()
			test.mutate(&v)

			if Validate("production", v) == nil {
				t.Fatal("expected validation error")
			}
		})
	}

	if err := Validate("production", validSettings()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateAcceptsRandomLocalSessionSecret(t *testing.T) {
	rawSecret := make([]byte, 32)
	if _, err := rand.Read(rawSecret); err != nil {
		t.Fatalf("generate session secret: %v", err)
	}

	value := validSettings()
	value.AuthDisabled = true

	value.SessionSecret = hex.EncodeToString(rawSecret)
	if err := Validate(EnvironmentDevelopment, value); err != nil {
		t.Fatalf("validate generated local session secret: %v", err)
	}
}

func TestValidateMigrationAlertsAcceptsDisplayNameSender(t *testing.T) {
	value := validSettings()
	value.AuthDisabled = true
	value.MigrationAlertsEnabled = true
	value.SMTPHost = "smtp.example.test"
	value.SMTPPort = 587
	value.SMTPUseStartTLS = true
	value.SMTPFrom = "Girdra <noreply@girdra.example>"
	value.MigrationAlertRecipients = []string{"ops@girdra.example"}

	if err := Validate("test", value); err != nil {
		t.Fatalf("display-name sender rejected: %v", err)
	}
}

func TestValidateObjectStorageRejectsBucketPath(t *testing.T) {
	value := normalize(validSettings())
	value.AuthDisabled = true
	value.ObjectStorageEnabled = true
	value.ObjectStorageEndpoint = "https://s3.example.com"
	value.ObjectStorageRegion = "us-east-1"
	value.ObjectStorageBucket = "/girdra-documents"
	value.ObjectStorageAccessKeyID = "access"
	value.ObjectStorageSecretKey = "secret"

	if err := Validate("test", value); err == nil {
		t.Fatal("Validate() error = nil, want bucket path validation error")
	}
}

func TestMCPDefaultsAndProductionValidation(t *testing.T) {
	value := normalize(validSettings())
	if value.MCPPublicBaseURL != "https://girdra.example" ||
		value.MCPAccessTokenTTLSeconds != 900 ||
		value.MCPCodeTTLSeconds != 300 ||
		value.MCPRefreshTokenTTLSeconds != 2592000 ||
		value.MCPSessionTimeoutSeconds != 1800 {
		t.Fatalf("unexpected MCP defaults: %+v", value)
	}

	value.MCPEnabled = true

	value.MCPAllowedOrigins = []string{"https://client.example"}
	if err := Validate("production", value); err != nil {
		t.Fatal(err)
	}

	for _, loopback := range []string{"http://localhost:5173", "http://127.0.0.1:5173", "http://[::1]:5173"} {
		candidate := value

		candidate.MCPAllowedOrigins = []string{loopback}
		if err := Validate("production", candidate); err != nil {
			t.Fatalf("loopback origin %q should be allowed: %v", loopback, err)
		}
	}

	for _, test := range []struct {
		name   string
		mutate func(*RuntimeSettings)
	}{
		{"missing origin", func(v *RuntimeSettings) { v.MCPAllowedOrigins = nil }},
		{"HTTP public URL", func(v *RuntimeSettings) { v.MCPPublicBaseURL = "http://girdra.example" }},
		{"wildcard origin", func(v *RuntimeSettings) { v.MCPAllowedOrigins = []string{"https://*.example"} }},
		{"invalid TTL order", func(v *RuntimeSettings) { v.MCPCodeTTLSeconds = v.MCPAccessTokenTTLSeconds }},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := value
			test.mutate(&candidate)

			if Validate("production", candidate) == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestLoadStateSeparatesTransientSetup(t *testing.T) {
	service := NewService(&repositoryStub{err: domain.ErrNotFound}, clockStub{})

	state, err := service.LoadState(context.Background(), "production")
	if err != nil || !state.SetupRequired || !state.Ephemeral ||
		state.Settings.AuthDisabled ||
		len(state.Settings.SessionSecret) < 32 {
		t.Fatalf("unexpected state: %+v err=%v", state, err)
	}
}

func TestLoadStateDevelopmentFallback(t *testing.T) {
	service := NewService(&repositoryStub{err: domain.ErrNotFound}, clockStub{})

	state, err := service.LoadState(context.Background(), "development")
	if err != nil || state.SetupRequired || !state.Settings.AuthDisabled {
		t.Fatalf("unexpected state: %+v err=%v", state, err)
	}
}

type builderStub struct {
	mu          sync.Mutex
	failVersion uint64
	builds      int
}

func (b *builderStub) Build(_ context.Context, state State) (any, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.builds++
	if state.Settings.Version == b.failVersion {
		return nil, errors.New("build failed")
	}

	return state.Settings.Version, nil
}

func TestControllerAtomicReloadAndLastKnownGood(t *testing.T) {
	repo := &repositoryStub{value: validSettings()}
	builder := &builderStub{}

	controller := NewController(
		NewService(repo, clockStub{}),
		builder,
		zap.NewNop(),
		"production",
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	first := controller.Current()

	repo.mu.Lock()
	repo.value.AllowedGoogleEmail = "new@example.com"
	repo.value.Version = 2
	repo.mu.Unlock()

	if err := controller.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	second := controller.Current()
	if first == second ||
		first.State.Settings.AllowedGoogleEmail != "owner@example.com" ||
		second.State.Settings.AllowedGoogleEmail != "new@example.com" {
		t.Fatalf(
			"snapshots are not immutable: first=%+v second=%+v",
			first,
			second,
		)
	}

	builder.failVersion = 3

	repo.mu.Lock()
	repo.value.Version = 3
	repo.mu.Unlock()

	if err := controller.Refresh(context.Background()); err == nil {
		t.Fatal("expected build failure")
	}

	current := controller.Current()
	if current.State.Settings.Version != 2 || current.ObservedVersion != 3 ||
		current.Refresh.LastError.Message == "" {
		t.Fatalf("last-known-good not retained: %+v", current)
	}
}

func TestControllerKeepsLastKnownGoodOnReadAndValidationErrors(t *testing.T) {
	repo := &repositoryStub{value: validSettings()}

	controller := NewController(
		NewService(repo, clockStub{}),
		&builderStub{},
		zap.NewNop(),
		"production",
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	repo.mu.Lock()
	repo.err = errors.New("mongo unavailable")
	repo.mu.Unlock()

	if controller.Refresh(context.Background()) == nil ||
		controller.Current().State.Settings.Version != 1 {
		t.Fatal("read failure replaced active snapshot")
	}

	repo.mu.Lock()
	repo.err = nil
	repo.value.SessionSecret = "short"
	repo.value.Version = 2
	repo.mu.Unlock()

	if controller.Refresh(context.Background()) == nil ||
		controller.Current().State.Settings.Version != 1 {
		t.Fatal("validation failure replaced active snapshot")
	}
}

func TestControllerPollerLifecycle(t *testing.T) {
	repo := &repositoryStub{value: validSettings()}
	builder := &builderStub{}
	controller := NewController(
		NewService(repo, clockStub{}),
		builder,
		zap.NewNop(),
		"production",
	)
	controller.interval = 10 * time.Millisecond
	lc := fxtest.NewLifecycle(t)
	controller.Run(lc)

	if err := lc.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	time.Sleep(35 * time.Millisecond)

	if err := lc.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}

	builder.mu.Lock()
	builds := builder.builds
	builder.mu.Unlock()

	if builds < 1 {
		t.Fatal("controller was not initialized")
	}

	time.Sleep(25 * time.Millisecond)
	builder.mu.Lock()
	defer builder.mu.Unlock()

	if builder.builds != builds {
		t.Fatal("poller continued after stop")
	}
}
