package migrationalert

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"
	"uuid"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/job"
	"go.girdra.dev/girdra/internal/mailer"
	"go.girdra.dev/girdra/internal/mailqueue"
	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/migrations"
	"go.girdra.dev/girdra/internal/settings"
)

const JobKind = "migration.failure.email"

type Service struct {
	jobs          job.Repository
	runner        *job.Runner
	mails         mailqueue.Repository
	clock         domain.Clock
	settings      *settings.Controller
	senderFactory func(mailer.Config) (mailer.Sender, error)
}

func NewService(
	jobs job.Repository,
	runner *job.Runner,
	mails mailqueue.Repository,
	clock domain.Clock,
	runtime *settings.Controller,
) *Service {
	return &Service{
		jobs:          jobs,
		runner:        runner,
		mails:         mails,
		clock:         clock,
		settings:      runtime,
		senderFactory: func(config mailer.Config) (mailer.Sender, error) { return mailer.NewService(config, nil) },
	}
}

func AsFailureNotifier(service *Service) migrations.FailureNotifier {
	return service
}

// QueueMail persists a mail and schedules the generic mail-drain job.
func (s *Service) QueueMail(ctx context.Context, subject, body, deduplicationKey string) (err error) {
	now := s.clock.Now().UTC()

	mailID := uuid.NewV7().String()

	value := mailqueue.Mail{
		ID:               mailID,
		From:             snapshotFrom(s.settings),
		Recipients:       snapshotRecipients(s.settings),
		Subject:          subject,
		Body:             body,
		Status:           mailqueue.StatusQueued,
		ScheduledAt:      now,
		DeduplicationKey: deduplicationKey,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	created := true

	if deduplicationKey == "" {
		err = s.mails.Enqueue(ctx, value)
	} else {
		created, err = s.mails.EnqueueUnique(ctx, value)
	}

	if err != nil || !created {
		return err
	}

	return s.enqueueDrain(ctx, now, mailID)
}

// NotifyMigrationFailure is best effort: the migration runner keeps the migration
// failure as the primary result even if enqueueing the alert fails.
func (s *Service) NotifyMigrationFailure(
	ctx context.Context,
	failure migrations.Failure,
) error {
	now := s.clock.Now().UTC()
	fingerprint := hashFailure(failure.Error)

	deployment := failure.DeploymentID
	if deployment == "" && s.settings != nil {
		if snapshot := s.settings.Current(); snapshot != nil {
			deployment = snapshot.State.Settings.AppDomain
		}
	}

	if deployment == "" {
		deployment = "unknown"
	}

	key := "migration:" + deployment + ":" + failure.Name + ":" + strconv.Itoa(
		failure.PreviousVersion,
	) + ":" + strconv.Itoa(
		failure.Version,
	) + ":" + fingerprint

	mailID := uuid.NewV7().String()

	values := map[string]string{
		"name": failure.Name, "version": strconv.Itoa(failure.Version),
		"previous": strconv.Itoa(failure.PreviousVersion), "deployment": deployment,
		"application": failure.AppVersion, "reference": fingerprint,
	}

	mailValue := mailqueue.Mail{
		ID: mailID, From: snapshotFrom(s.settings), Recipients: snapshotRecipients(s.settings),
		Subject: message.Text("mail.migration_failed.subject", values),
		Body:    message.Text("mail.migration_failed.body", values),
		Status:  mailqueue.StatusQueued, ScheduledAt: now, DeduplicationKey: key, CreatedAt: now, UpdatedAt: now,
	}

	created, err := s.mails.EnqueueUnique(ctx, mailValue)
	if err != nil {
		return err
	}

	if !created {
		return nil
	}

	return s.enqueueDrain(ctx, now, mailID)
}

// HandleJob sends an alert from persisted, non-sensitive correlation data.
func Register(runner *job.Runner, service *Service) {
	runner.Register(JobKind, service.HandleJob)
}

func (s *Service) enqueueDrain(
	ctx context.Context,
	now time.Time,
	mailID string,
) (err error) {
	id := uuid.NewV7().String()

	value := job.Job{
		ID:               id,
		Kind:             JobKind,
		Status:           job.StatusPending,
		ScheduledAt:      now,
		DeduplicationKey: "mail-drain:" + mailID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if unique, ok := s.jobs.(job.UniqueRepository); ok {
		_, err = unique.EnqueueUnique(ctx, value)
	} else {
		err = s.jobs.Enqueue(ctx, value)
	}

	if err == nil && s.runner != nil {
		s.runner.Trigger()
	}

	return err
}

func (s *Service) HandleJob(ctx context.Context, _ job.Job) error {
	if s.settings == nil {
		return errors.New("migration alerts are off or the configuration is not available")
	}

	snapshot := s.settings.Current()
	if snapshot == nil || !snapshot.State.Settings.MigrationAlertsEnabled {
		return errors.New("migration alerts are off or the configuration is not available")
	}

	cfg := mailer.Config{
		Host:       snapshot.State.Settings.SMTPHost,
		Port:       snapshot.State.Settings.SMTPPort,
		TLS:        snapshot.State.Settings.SMTPUseTLS,
		StartTLS:   snapshot.State.Settings.SMTPUseStartTLS,
		Username:   snapshot.State.Settings.SMTPUsername,
		Password:   snapshot.State.Settings.SMTPPassword,
		From:       snapshot.State.Settings.SMTPFrom,
		Recipients: snapshot.State.Settings.MigrationAlertRecipients,
	}

	sender, err := s.senderFactory(cfg)
	if err != nil {
		return err
	}

	var sendErrors []error

	for {
		mailValue, claimErr := s.mails.ClaimDue(
			ctx,
			s.clock.Now().UTC(),
			5*time.Minute,
		)
		if errors.Is(claimErr, domain.ErrNotFound) {
			return errors.Join(sendErrors...)
		}

		if claimErr != nil {
			return errors.Join(append(sendErrors, claimErr)...)
		}

		if sendErr := sender.SendAlert(
			ctx,
			mailer.Alert{Subject: mailValue.Subject, Body: mailValue.Body},
		); sendErr != nil {
			sendErrors = append(sendErrors, s.failMail(mailValue, sendErr))

			continue
		}

		if markErr := s.mails.MarkSent(ctx, mailValue.ID, s.clock.Now().UTC()); markErr != nil {
			sendErrors = append(sendErrors, markErr)
		}
	}
}

func (s *Service) failMail(value mailqueue.Mail, sendErr error) error {
	now := s.clock.Now().UTC()

	return errors.Join(
		sendErr,
		s.mails.MarkFailed(
			context.Background(),
			value.ID,
			sendErr.Error(),
			now,
			now.Add(2*time.Minute),
			3,
		),
	)
}

func snapshotFrom(runtime *settings.Controller) string {
	if runtime != nil {
		if snapshot := runtime.Current(); snapshot != nil {
			return snapshot.State.Settings.SMTPFrom
		}
	}

	return ""
}

func snapshotRecipients(runtime *settings.Controller) []string {
	if runtime != nil {
		if snapshot := runtime.Current(); snapshot != nil {
			return append(
				[]string(nil),
				snapshot.State.Settings.MigrationAlertRecipients...)
		}
	}

	return nil
}

func hashFailure(value error) string {
	text := "migration failure"
	if value != nil {
		text = value.Error()
	}

	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:8])
}

var _ migrations.FailureNotifier = (*Service)(nil)
