package app

import (
	"context"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type missingSettingsRepository struct{}

func (missingSettingsRepository) Get(
	context.Context,
) (settings.RuntimeSettings, error) {
	return settings.RuntimeSettings{}, domain.ErrNotFound
}

func (missingSettingsRepository) Save(
	_ context.Context,
	value settings.RuntimeSettings,
) (settings.RuntimeSettings, error) {
	return value, nil
}

func TestApplicationModuleFxGraphResolvesOIDCProviderDependencies(t *testing.T) {
	if err := fx.ValidateApp(Module); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeControllerInitializesProductionSetupBeforeHTTP(t *testing.T) {
	service := settings.NewService(
		missingSettingsRepository{},
		domain.UTCClock{},
	)

	controller := NewRuntimeController(
		service,
		auth.NewBuilder(config.Config{Environment: "production"}),
		config.Config{Environment: "production"},
		zap.NewNop(),
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	snapshot := controller.Current()
	if !snapshot.State.SetupRequired || snapshot.State.Settings.AuthDisabled ||
		len(snapshot.State.Settings.SessionSecret) < 32 {
		t.Fatalf("unexpected runtime state: %+v", snapshot.State)
	}
}
