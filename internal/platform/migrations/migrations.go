// Package migrations runs the versioned data migrations, in order, before the
// application serves any request.
//
// A new database is created directly at the current version: it never replays
// the history. A migration must be idempotent, because an attempt interrupted
// or failed half-way is run again at the next start.
package migrations

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Baseline is the schema version of the first public release. Older databases
// were written by the private predecessor of the project and are refused.
const Baseline = 42

const (
	defaultLeaseRenewalInterval = 10 * time.Second
	finalizationTimeout         = 5 * time.Second
)

var (
	// ErrUnknownDatabase protects a database that holds data the application
	// did not write.
	ErrUnknownDatabase = errors.New("the database is not empty and has no schema version")
	// ErrUnsupportedVersion is returned for a schema this release cannot read.
	ErrUnsupportedVersion = errors.New("unsupported schema version")
)

// Migration is one versioned, idempotent change of the stored data.
type Migration struct {
	Version int
	Name    string
	Up      func(context.Context) error
}

// Failure describes a failed migration to the notifiers.
type Failure struct {
	Version         int
	PreviousVersion int
	Name            string
	DeploymentID    string
	AppVersion      string
	Error           error
}

type FailureNotifier interface {
	NotifyMigrationFailure(ctx context.Context, failure Failure) error
}

// Lease is the temporary ownership of the migration lock.
type Lease string

// Store persists the schema version and the lock.
type Store interface {
	// Ensure records version for an empty database. It returns
	// ErrUnknownDatabase when data exists without any recorded version.
	Ensure(ctx context.Context, version int) error
	Version(ctx context.Context) (int, error)
	Acquire(ctx context.Context) (Lease, error)
	Renew(ctx context.Context, lease Lease) error
	Release(ctx context.Context, lease Lease) error
	MarkStarted(ctx context.Context, lease Lease, version int, name string) error
	MarkFailed(ctx context.Context, lease Lease, version int, name string, cause error) error
	SetVersion(ctx context.Context, lease Lease, version int) error
}

// Runner applies the missing migrations under an exclusive lease.
type Runner struct {
	store         Store
	migrations    []Migration
	notifiers     []FailureNotifier
	renewInterval time.Duration
}

// NewRunner checks that versions follow Baseline without any gap.
func NewRunner(store Store, migrations []Migration, notifiers ...FailureNotifier) (*Runner, error) {
	if store == nil {
		return nil, errors.New("migration store is missing")
	}

	for index, migration := range migrations {
		if expected := Baseline + index + 1; migration.Version != expected {
			return nil, fmt.Errorf(
				"migration %q has version %d, expected %d",
				migration.Name,
				migration.Version,
				expected,
			)
		}

		if migration.Name == "" || migration.Up == nil {
			return nil, fmt.Errorf("migration %d is incomplete", migration.Version)
		}
	}

	return &Runner{
		store:         store,
		migrations:    migrations,
		notifiers:     slices.DeleteFunc(notifiers, func(n FailureNotifier) bool { return n == nil }),
		renewInterval: defaultLeaseRenewalInterval,
	}, nil
}

// Latest is the schema version written by this release.
func (r *Runner) Latest() int { return Baseline + len(r.migrations) }

// Run brings the database to the latest version.
func (r *Runner) Run(ctx context.Context) (err error) {
	if err = r.store.Ensure(ctx, r.Latest()); err != nil {
		return fmt.Errorf("prepare the schema version: %w", err)
	}

	lease, err := r.store.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire the migration lock: %w", err)
	}

	runCtx, cancel := context.WithCancelCause(ctx)
	renewalDone := make(chan struct{})

	go r.renew(runCtx, cancel, lease, renewalDone)

	defer func() {
		cancel(nil)
		<-renewalDone

		releaseCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), finalizationTimeout)
		defer stop()

		if releaseErr := r.store.Release(releaseCtx, lease); releaseErr != nil && err == nil {
			err = fmt.Errorf("release the migration lock: %w", releaseErr)
		}
	}()

	current, err := r.store.Version(runCtx)
	if err != nil {
		return fmt.Errorf("read the schema version: %w", err)
	}

	if current < Baseline || current > r.Latest() {
		return fmt.Errorf(
			"%w: the database is at version %d, this release supports %d to %d",
			ErrUnsupportedVersion, current, Baseline, r.Latest(),
		)
	}

	for _, migration := range r.migrations[current-Baseline:] {
		if err = r.apply(runCtx, lease, migration); err != nil {
			return err
		}
	}

	return nil
}

// renew keeps the lease alive. Losing it cancels the run, which is then no
// longer exclusive.
func (r *Runner) renew(ctx context.Context, cancel context.CancelCauseFunc, lease Lease, done chan<- struct{}) {
	defer close(done)

	ticker := time.NewTicker(r.renewInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.store.Renew(ctx, lease); err != nil && ctx.Err() == nil {
				cancel(fmt.Errorf("renew the migration lock: %w", err))

				return
			}
		}
	}
}

func (r *Runner) apply(ctx context.Context, lease Lease, migration Migration) error {
	if err := r.store.MarkStarted(ctx, lease, migration.Version, migration.Name); err != nil {
		return fmt.Errorf("record the start of migration %d: %w", migration.Version, err)
	}

	err := migration.Up(ctx)
	if cause := context.Cause(ctx); cause != nil {
		err = errors.Join(err, cause)
	}

	if err != nil {
		return r.fail(ctx, lease, migration, err)
	}

	if err := r.store.SetVersion(ctx, lease, migration.Version); err != nil {
		return fmt.Errorf("record migration %d: %w", migration.Version, err)
	}

	return nil
}

func (r *Runner) fail(ctx context.Context, lease Lease, migration Migration, cause error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalizationTimeout)
	defer cancel()

	result := fmt.Errorf("migration %d (%s): %w", migration.Version, migration.Name, cause)

	if err := r.store.MarkFailed(ctx, lease, migration.Version, migration.Name, cause); err != nil {
		result = errors.Join(result, fmt.Errorf("record the failure: %w", err))
	}

	for _, notifier := range r.notifiers {
		if err := notifier.NotifyMigrationFailure(ctx, Failure{
			Version:         migration.Version,
			PreviousVersion: migration.Version - 1,
			Name:            migration.Name,
			Error:           cause,
		}); err != nil {
			result = errors.Join(result, fmt.Errorf("notify the failure: %w", err))
		}
	}

	return result
}
