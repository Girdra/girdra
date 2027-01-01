package settings

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/fx"
	"go.uber.org/zap"

	"go.girdra.dev/girdra/internal/message"
)

const PollInterval = 3 * time.Second

type State struct {
	Settings      RuntimeSettings
	SetupRequired bool
	Ephemeral     bool
}

type RefreshStatus struct {
	LastAttemptAt *time.Time
	LastSuccessAt *time.Time
	LastError     message.Detail
}

type Snapshot struct {
	State           State
	Runtime         any
	ObservedVersion uint64
	Refresh         RefreshStatus
}

type Builder interface {
	Build(context.Context, State) (any, error)
}

type Controller struct {
	service     *Service
	builder     Builder
	environment string
	logger      *zap.Logger
	interval    time.Duration
	changeCheck ChangeCheck
	current     atomic.Pointer[Snapshot]
	mu          sync.Mutex
}

func NewController(
	service *Service,
	builder Builder,
	logger *zap.Logger,
	environment string,
) *Controller {
	return &Controller{
		service:     service,
		builder:     builder,
		logger:      logger,
		environment: environment,
		interval:    PollInterval,
	}
}

// ChangeCheck refuses a settings change that would break data already stored.
type ChangeCheck func(ctx context.Context, previous, next RuntimeSettings) error

// WithChangeCheck sets the check that Update runs before saving. Call it before Run.
func (c *Controller) WithChangeCheck(check ChangeCheck) { c.changeCheck = check }

func (c *Controller) Current() *Snapshot {
	return c.current.Load()
}

func (c *Controller) Initialize(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	state, err := c.service.LoadState(ctx, c.environment)
	if err != nil {
		return err
	}

	compiled, err := c.builder.Build(ctx, state)
	if err != nil {
		return fmt.Errorf("build runtime settings: %w", err)
	}

	now := time.Now().UTC()
	c.current.Store(
		&Snapshot{
			State:           state,
			Runtime:         compiled,
			ObservedVersion: state.Settings.Version,
			Refresh: RefreshStatus{
				LastAttemptAt: &now,
				LastSuccessAt: &now,
			},
		},
	)

	return nil
}

func (c *Controller) Refresh(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	previous := c.current.Load()
	if previous == nil {
		return errors.New("runtime settings controller is not initialized")
	}

	now := time.Now().UTC()

	state, err := c.service.LoadState(ctx, c.environment)
	if err != nil {
		c.storeRefreshFailure(previous, now, err)

		return err
	}

	if sameState(previous.State, state) {
		next := *previous
		next.Refresh.LastAttemptAt = &now
		next.Refresh.LastSuccessAt = &now
		next.Refresh.LastError = message.Detail{}
		c.current.Store(&next)

		return nil
	}

	compiled, err := c.builder.Build(ctx, state)
	if err != nil {
		c.storeRefreshFailureVersion(previous, now, state.Settings.Version, err)

		return fmt.Errorf("build runtime settings: %w", err)
	}

	c.current.Store(
		&Snapshot{
			State:           state,
			Runtime:         compiled,
			ObservedVersion: state.Settings.Version,
			Refresh: RefreshStatus{
				LastAttemptAt: &now,
				LastSuccessAt: &now,
			},
		},
	)
	c.logger.Info(
		"runtime settings activated",
		zap.Uint64("version", state.Settings.Version),
	)

	return nil
}

func (c *Controller) Update(
	ctx context.Context,
	value RuntimeSettings,
) (RuntimeSettings, error) {
	// Before the lock: the check may wait for a remote storage. The version
	// comparison made on save still refuses a concurrent change.
	if previous := c.current.Load(); previous != nil && c.changeCheck != nil {
		if err := c.changeCheck(ctx, previous.State.Settings, normalize(value)); err != nil {
			return RuntimeSettings{}, err
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	previous := c.current.Load()
	if previous == nil {
		return RuntimeSettings{}, errors.New(
			"runtime settings controller is not initialized",
		)
	}

	stored, err := c.service.Save(ctx, c.environment, value)
	if err != nil {
		return RuntimeSettings{}, err
	}

	state := State{Settings: stored}

	compiled, err := c.builder.Build(ctx, state)
	if err != nil {
		now := time.Now().UTC()
		c.storeRefreshFailureVersion(previous, now, stored.Version, err)

		return RuntimeSettings{}, fmt.Errorf(
			"settings persisted but activation failed: %w",
			err,
		)
	}

	now := time.Now().UTC()
	c.current.Store(
		&Snapshot{
			State:           state,
			Runtime:         compiled,
			ObservedVersion: stored.Version,
			Refresh: RefreshStatus{
				LastAttemptAt: &now,
				LastSuccessAt: &now,
			},
		},
	)
	c.logger.Info(
		"runtime settings updated and activated",
		zap.Uint64("version", stored.Version),
	)

	return stored, nil
}

func (c *Controller) storeRefreshFailure(
	previous *Snapshot,
	now time.Time,
	err error,
) {
	c.storeRefreshFailureVersion(previous, now, previous.ObservedVersion, err)
}

func (c *Controller) storeRefreshFailureVersion(
	previous *Snapshot,
	now time.Time,
	version uint64,
	err error,
) {
	next := *previous
	next.ObservedVersion = version
	next.Refresh.LastAttemptAt = &now
	next.Refresh.LastError = message.DetailOf(message.SettingsRefreshFailed.New())
	c.current.Store(&next)
	c.logger.Warn(
		"runtime settings refresh failed; keeping last-known-good",
		zap.Error(err),
	)
}

func sameState(a, b State) bool {
	if a.Ephemeral && b.Ephemeral {
		return a.SetupRequired == b.SetupRequired &&
			a.Settings.AuthDisabled == b.Settings.AuthDisabled
	}

	return a.SetupRequired == b.SetupRequired && a.Ephemeral == b.Ephemeral &&
		a.Settings.Version == b.Settings.Version &&
		a.Settings.UpdatedAt.Equal(b.Settings.UpdatedAt)
}

func (c *Controller) Run(lc fx.Lifecycle) {
	var (
		cancel context.CancelFunc
		done   chan struct{}
	)

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if err := c.Initialize(ctx); err != nil {
				return err
			}

			var pollCtx context.Context

			//nolint:gosec // G118: cancel is invoked by the OnStop hook below.
			pollCtx, cancel = context.WithCancel(context.Background())

			done = make(chan struct{})
			go func() {
				defer close(done)

				ticker := time.NewTicker(c.interval)
				defer ticker.Stop()

				for {
					select {
					case <-pollCtx.Done():
						return
					case <-ticker.C:
						refreshCtx, refreshCancel := context.WithTimeout(
							pollCtx,
							c.interval,
						)
						_ = c.Refresh(refreshCtx)

						refreshCancel()
					}
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			if cancel == nil {
				return nil
			}

			cancel()

			select {
			case <-done:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	})
}
