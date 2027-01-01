package recurrence

import (
	"context"
	"errors"
	"time"

	"go.girdra.dev/girdra/internal/notification"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

const schedulerInterval = time.Minute

var errSchedulerBatchLimit = errors.New("recurrence scheduler batch limit reached")

type Executor interface {
	Execute(context.Context, Rule, Occurrence) error
}

// Scheduler delivers due recurrence occurrences through the persisted Inbox
// event. The occurrence and notification identities make retries safe.
type Scheduler struct {
	service       *Service
	notifications *notification.Service
	logger        *zap.Logger
	executor      Executor
}

func NewScheduler(service *Service, notifications *notification.Service, logger *zap.Logger) *Scheduler {
	return &Scheduler{service: service, notifications: notifications, logger: logger}
}

func (s *Scheduler) WithExecutor(executor Executor) {
	s.executor = executor
}

func (s *Scheduler) Run(lifecycle fx.Lifecycle) {
	var (
		cancel context.CancelFunc
		done   chan struct{}
	)

	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			ctx, stop := context.WithCancel(context.Background()) //nolint:gosec // stopped by the lifecycle OnStop hook

			cancel, done = stop, make(chan struct{})
			go s.loop(ctx, done)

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

func (s *Scheduler) loop(ctx context.Context, done chan<- struct{}) {
	defer close(done)

	ticker := time.NewTicker(schedulerInterval)
	defer ticker.Stop()

	for {
		if err := s.runOnce(ctx); err != nil && ctx.Err() == nil {
			s.logger.Error("recurrence processing failed", zap.Error(err))
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Scheduler) runOnce(ctx context.Context) error {
	runCtx, cancel := context.WithTimeout(ctx, schedulerInterval)
	defer cancel()

	processed := 0

	return s.service.ProcessDue(runCtx, func(
		ctx context.Context,
		rule Rule,
		occurrence Occurrence,
	) error {
		if processed >= 100 {
			return errSchedulerBatchLimit
		}

		processed++

		if s.executor != nil {
			if err := s.executor.Execute(ctx, rule, occurrence); err != nil {
				return err
			}
		}

		_, err := s.notifications.NotifyOccurrence(ctx, notification.RecurrenceOccurrence{
			RuleID: rule.ID, OccurrenceAt: occurrence.StartAt,
			DueAt: occurrence.StartAt, UserID: rule.OwnerID,
			WorkspaceID: rule.WorkspaceID, ItemID: occurrence.TargetID,
			Title: rule.Title, Body: rule.Body, Route: rule.Route,
		})

		return err
	})
}
