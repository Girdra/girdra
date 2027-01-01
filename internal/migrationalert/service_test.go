package migrationalert

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/job"
	"go.girdra.dev/girdra/internal/mailqueue"
	"go.girdra.dev/girdra/internal/platform/migrations"
)

type alertTestClock struct{ now time.Time }

func (c alertTestClock) Now() time.Time { return c.now }

type alertTestJobs struct{ values []job.Job }

func (r *alertTestJobs) ClaimDue(
	context.Context,
	time.Time,
	time.Duration,
) (job.Job, error) {
	return job.Job{}, domain.ErrNotFound
}

func (r *alertTestJobs) Complete(
	context.Context,
	string,
	time.Time,
) error {
	return nil
}

func (r *alertTestJobs) Fail(
	context.Context,
	string,
	string,
	time.Time,
	time.Time,
) error {
	return nil
}

func (r *alertTestJobs) Enqueue(_ context.Context, value job.Job) error {
	r.values = append(r.values, value)

	return nil
}

type alertTestMails struct {
	values map[string]mailqueue.Mail
	keys   map[string]string
}

func (r *alertTestMails) Enqueue(
	context.Context,
	mailqueue.Mail,
) error {
	return nil
}

func (r *alertTestMails) EnqueueUnique(
	_ context.Context,
	value mailqueue.Mail,
) (bool, error) {
	if r.values == nil {
		r.values = map[string]mailqueue.Mail{}
		r.keys = map[string]string{}
	}

	if existing, ok := r.keys[value.DeduplicationKey]; ok {
		_ = existing

		return false, nil
	}

	r.keys[value.DeduplicationKey] = value.ID
	r.values[value.ID] = value

	return true, nil
}

func (*alertTestMails) ClaimDue(
	context.Context,
	time.Time,
	time.Duration,
) (mailqueue.Mail, error) {
	return mailqueue.Mail{}, domain.ErrNotFound
}

func (*alertTestMails) MarkSent(
	context.Context,
	string,
	time.Time,
) error {
	return nil
}

func (*alertTestMails) MarkFailed(
	context.Context,
	string,
	string,
	time.Time,
	time.Time,
	int,
) error {
	return nil
}

func (*alertTestMails) MarkDeadLetter(
	context.Context,
	string,
	string,
	time.Time,
) error {
	return nil
}

func (*alertTestMails) Replay(
	context.Context,
	string,
	time.Time,
) error {
	return nil
}

func TestNotifyMigrationFailurePersistsCorrelatedDeduplicatedAlert(
	t *testing.T,
) {
	mails := &alertTestMails{}
	jobs := &alertTestJobs{}
	service := NewService(
		jobs,
		nil,
		mails,
		alertTestClock{now: time.Date(2026, 8, 18, 10, 0, 0, 0, time.UTC)},
		nil,
	)
	failure := migrations.Failure{
		Version:         2,
		PreviousVersion: 1,
		Name:            "purchase-links-v1",
		DeploymentID:    "production:girdra",
		AppVersion:      "build-42",
		Error:           errors.New("invalid product URL"),
	}

	if err := service.NotifyMigrationFailure(context.Background(), failure); err != nil {
		t.Fatal(err)
	}

	if err := service.NotifyMigrationFailure(context.Background(), failure); err != nil {
		t.Fatal(err)
	}

	if len(mails.values) != 1 {
		t.Fatalf(
			"persisted alerts = %d, want one deduplicated alert",
			len(mails.values),
		)
	}

	if len(jobs.values) != 1 {
		t.Fatalf("drain jobs = %d, want one job", len(jobs.values))
	}

	for _, value := range mails.values {
		if !strings.Contains(
			value.DeduplicationKey,
			"production:girdra:purchase-links-v1:1:2:",
		) {
			t.Fatalf(
				"deduplication key = %q, missing immutable correlation",
				value.DeduplicationKey,
			)
		}

		for _, expected := range []string{"version 2", "previous version 1", "production:girdra", "build-42"} {
			if !strings.Contains(value.Body, expected) {
				t.Errorf("alert body = %q, missing %q", value.Body, expected)
			}
		}

		if strings.Contains(value.Body, "invalid product URL") {
			t.Fatal(
				"alert body contains raw technical error instead of its fingerprint",
			)
		}
	}
}

func TestHandleJobWithoutRuntimeSettingsDoesNotSend(t *testing.T) {
	service := NewService(
		nil,
		nil,
		&alertTestMails{},
		alertTestClock{now: time.Now().UTC()},
		nil,
	)
	if err := service.HandleJob(context.Background(), job.Job{Kind: JobKind}); err == nil {
		t.Fatal("HandleJob should reject missing runtime settings")
	}
}
