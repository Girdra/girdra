package api

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/option"
	"go.girdra.dev/girdra/internal/platform/auth"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/productivity"
	"go.girdra.dev/girdra/internal/settings"
	"go.uber.org/zap"
)

type fixedClock struct{}

func (fixedClock) Now() time.Time {
	return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
}

type runtimeRepository struct {
	value   settings.RuntimeSettings
	missing bool
}

func (r *runtimeRepository) Get(context.Context) (settings.RuntimeSettings, error) {
	if r.missing {
		return settings.RuntimeSettings{}, domain.ErrNotFound
	}

	return r.value, nil
}

func (r *runtimeRepository) Save(
	_ context.Context,
	value settings.RuntimeSettings,
) (settings.RuntimeSettings, error) {
	if value.Version != r.value.Version {
		return settings.RuntimeSettings{}, domain.ErrConflict
	}

	value.Version++
	value.UpdatedAt = fixedClock{}.Now()
	r.value = value

	return value, nil
}

type memoryOptions struct{ values map[string]option.Option }

func (r *memoryOptions) Create(_ context.Context, value option.Option) error {
	if _, ok := r.values[value.ID]; ok {
		return domain.ErrConflict
	}

	r.values[value.ID] = value

	return nil
}

func (r *memoryOptions) Update(_ context.Context, value option.Option) error {
	if _, ok := r.values[value.ID]; !ok {
		return domain.ErrNotFound
	}

	r.values[value.ID] = value

	return nil
}

func (r *memoryOptions) Get(_ context.Context, id string) (option.Option, error) {
	value, ok := r.values[id]
	if !ok {
		return option.Option{}, domain.ErrNotFound
	}

	return value, nil
}

func (r *memoryOptions) List(_ context.Context, filter option.Filter) ([]option.Option, error) {
	values := make([]option.Option, 0, len(r.values))
	for _, value := range r.values {
		if filter.Type != "" && value.Type != filter.Type {
			continue
		}

		if filter.Active != nil && value.Active != *filter.Active {
			continue
		}

		values = append(values, value)
	}

	return values, nil
}

// These parameter-only types keep the shared HTTP test constructors compatible
// with callers that predate the removal of the purchase and quote APIs.
type memoryPurchases struct{}

type memoryQuotes struct{}

func testRouter(t *testing.T) *httptest.Server {
	t.Helper()

	return testRouterWithRuntime(
		t,
		nil,
		config.Config{Environment: "development"},
		settings.State{
			Settings: settings.RuntimeSettings{
				AuthDisabled:  true,
				SessionSecret: "a secret long enough for secure session cookies",
				Version:       1,
				UpdatedAt:     fixedClock{}.Now(),
			},
		},
	)
}

func testRouterWithPurchases(
	t *testing.T,
	purchases *memoryPurchases,
	configure ...func(*Handler),
) *httptest.Server {
	t.Helper()

	return testRouterWithRuntime(
		t,
		purchases,
		config.Config{Environment: "development"},
		settings.State{
			Settings: settings.RuntimeSettings{
				AuthDisabled:  true,
				SessionSecret: "a secret long enough for secure session cookies",
				Version:       1,
				UpdatedAt:     fixedClock{}.Now(),
			},
		},
		configure...,
	)
}

func testRouterWithRuntime(
	t *testing.T,
	_ *memoryPurchases,
	cfg config.Config,
	state settings.State,
	configure ...func(*Handler),
) *httptest.Server {
	t.Helper()

	return testRouterWithRuntimeAndQuotes(t, nil, nil, cfg, state, configure...)
}

func testRouterWithRuntimeAndQuotes(
	t *testing.T,
	_ *memoryPurchases,
	_ *memoryQuotes,
	cfg config.Config,
	state settings.State,
	configure ...func(*Handler),
) *httptest.Server {
	t.Helper()

	repository := &runtimeRepository{value: state.Settings, missing: state.SetupRequired}

	controller := settings.NewController(
		settings.NewService(repository, fixedClock{}),
		auth.NewBuilder(cfg),
		zap.NewNop(),
		cfg.Environment,
	)
	if err := controller.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	authn := auth.NewManager(controller)
	options := &memoryOptions{values: map[string]option.Option{}}
	clock := fixedClock{}
	handler := NewHandler(
		option.NewService(options, clock),
		controller,
		nil,
		nil,
		nil,
		nil,
		nil,
	)
	ConfigureProductivityConfiguration(
		handler,
		productivity.NewConfigurationService(newHTTPConfigurationRepository(), clock),
	)

	for _, setup := range configure {
		setup(handler)
	}

	return httptest.NewServer(NewRouter(cfg, zap.NewNop(), authn, handler))
}
