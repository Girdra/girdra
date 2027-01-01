package job

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"go.uber.org/fx"

	"go.girdra.dev/girdra/internal/domain"
)

type Status string

const (
	StatusQueued     Status = "queued"
	StatusSending    Status = "sending"
	StatusSent       Status = "sent"
	StatusFailed     Status = "failed"
	StatusDeadLetter Status = "dead_letter"

	// Compatibility aliases for the generic job API.
	StatusPending   = StatusQueued
	StatusRunning   = StatusSending
	StatusSucceeded = StatusSent
)

type Job struct {
	ID               string
	Kind             string
	Status           Status
	Payload          map[string]string
	ScheduledAt      time.Time
	StartedAt        *time.Time
	FinishedAt       *time.Time
	LockedUntil      *time.Time
	Attempts         int
	LastError        string
	DeduplicationKey string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (j Job) Validate() error {
	if strings.TrimSpace(j.ID) == "" || strings.TrimSpace(j.Kind) == "" {
		return fmt.Errorf("%w: job identity is required", domain.ErrInvalid)
	}

	if j.Status != StatusPending && j.Status != StatusRunning &&
		j.Status != StatusSucceeded &&
		j.Status != StatusFailed &&
		j.Status != StatusDeadLetter {
		return fmt.Errorf(
			"%w: invalid job status: %s, %s",
			domain.ErrInvalid,
			j.ID,
			j.Kind,
		)
	}

	return nil
}

type Repository interface {
	ClaimDue(context.Context, time.Time, time.Duration) (Job, error)
	Complete(context.Context, string, time.Time) error
	Fail(context.Context, string, string, time.Time, time.Time) error
	Enqueue(context.Context, Job) error
}

// UniqueRepository provides optional atomic deduplication and operator replay.
type UniqueRepository interface {
	EnqueueUnique(context.Context, Job) (bool, error)
	Replay(context.Context, string, time.Time) error
}

type DeadLetterRepository interface {
	DeadLetter(context.Context, string, string, time.Time) error
}
type (
	Handler func(context.Context, Job) error
	Runner  struct {
		repository  Repository
		clock       domain.Clock
		handlers    map[string]Handler
		interval    time.Duration
		lease       time.Duration
		maxAttempts int
		wake        chan struct{}
		observer    func(kind, outcome string)
	}
)

// Outcomes of one attempt, given to the observer.
const (
	OutcomeSucceeded  = "succeeded"
	OutcomeRetried    = "retried"
	OutcomeDeadLetter = "dead_letter"

	// kindUnknown stands for the stored kinds that have no handler.
	kindUnknown = "unknown"
)

const SchedulerInterval = 5 * time.Second

func NewRunner(repository Repository, clock domain.Clock) *Runner {
	return &Runner{
		repository:  repository,
		clock:       clock,
		handlers:    map[string]Handler{},
		interval:    SchedulerInterval,
		lease:       5 * time.Minute,
		maxAttempts: 3,
		wake:        make(chan struct{}, 1),
	}
}

func (r *Runner) Register(
	kind string,
	handler Handler,
) {
	r.handlers[kind] = handler
}

// Kinds lists the kinds that have a handler.
func (r *Runner) Kinds() []string { return slices.Sorted(maps.Keys(r.handlers)) }

// SetObserver is called once at start, to follow the outcome of each attempt.
func (r *Runner) SetObserver(observer func(kind, outcome string)) { r.observer = observer }

func (r *Runner) observe(kind, outcome string) {
	if r.observer != nil {
		r.observer(kind, outcome)
	}
}

// Trigger requests an immediate scheduler cycle after work has been persisted.
func (r *Runner) Trigger() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *Runner) Run(lc fx.Lifecycle) {
	var (
		cancel context.CancelFunc
		done   chan struct{}
	)

	lc.Append(fx.Hook{OnStart: func(context.Context) error {
		//nolint:gosec // G118: stop is kept in cancel and invoked by the OnStop hook.
		ctx, stop := context.WithCancel(context.Background())
		cancel = stop

		done = make(chan struct{})
		go func() {
			defer close(done)

			ticker := time.NewTicker(r.interval)
			defer ticker.Stop()

			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					callCtx, callCancel := context.WithTimeout(ctx, r.lease)
					_ = r.ExecuteDue(callCtx)

					callCancel()
				case <-r.wake:
					callCtx, callCancel := context.WithTimeout(ctx, r.lease)
					_ = r.ExecuteDue(callCtx)

					callCancel()
				}
			}
		}()

		return nil
	}, OnStop: func(ctx context.Context) error {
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
	}})
}

// ExecuteOnce claims and executes at most one due job.
func (r *Runner) ExecuteOnce(ctx context.Context) error {
	now := r.clock.Now().UTC()

	value, err := r.repository.ClaimDue(ctx, now, r.lease)
	if err != nil {
		return err
	}

	handler, ok := r.handlers[value.Kind]
	if !ok {
		r.observe(kindUnknown, OutcomeRetried)

		return r.repository.Fail(
			ctx,
			value.ID,
			"no handler for the job "+value.Kind,
			now,
			now.Add(r.retryDelay(value.Attempts)),
		)
	}

	if err := handler(ctx, value); err != nil {
		if value.Attempts >= r.maxAttempts {
			if dead, ok := r.repository.(DeadLetterRepository); ok {
				r.observe(value.Kind, OutcomeDeadLetter)

				return dead.DeadLetter(ctx, value.ID, err.Error(), now)
			}
		}

		r.observe(value.Kind, OutcomeRetried)

		return r.repository.Fail(
			ctx,
			value.ID,
			err.Error(),
			now,
			now.Add(r.retryDelay(value.Attempts)),
		)
	}

	r.observe(value.Kind, OutcomeSucceeded)

	return r.repository.Complete(ctx, value.ID, now)
}

// ExecuteDue drains all jobs currently due. A missing job is a normal idle cycle.
func (r *Runner) ExecuteDue(ctx context.Context) error {
	for {
		err := r.ExecuteOnce(ctx)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}

		if err != nil {
			return err
		}
	}
}

// Replay requests one explicit retry of a dead-letter or failed alert job.
// It never invokes the handler and therefore cannot replay a migration.
func (r *Runner) Replay(ctx context.Context, id string) error {
	repository, ok := r.repository.(UniqueRepository)
	if !ok {
		return fmt.Errorf("the repository does not support a manual replay")
	}

	return repository.Replay(ctx, id, r.clock.Now().UTC())
}

func (r *Runner) retryDelay(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}

	delay := time.Duration(1<<min(attempts, 6)) * time.Minute

	return delay
}
