package job

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

type runnerTestRepository struct {
	claimed    []Job
	failed     []string
	deadLetter []string
	replayed   []string
}

func (r *runnerTestRepository) ClaimDue(
	context.Context,
	time.Time,
	time.Duration,
) (Job, error) {
	if len(r.claimed) == 0 {
		return Job{}, domain.ErrNotFound
	}

	value := r.claimed[0]
	r.claimed = r.claimed[1:]

	return value, nil
}

func (*runnerTestRepository) Complete(
	context.Context,
	string,
	time.Time,
) error {
	return nil
}

func (r *runnerTestRepository) Fail(
	_ context.Context,
	id, _ string,
	_ time.Time,
	_ time.Time,
) error {
	r.failed = append(r.failed, id)

	return nil
}
func (*runnerTestRepository) Enqueue(context.Context, Job) error { return nil }

func (r *runnerTestRepository) DeadLetter(
	_ context.Context,
	id, _ string,
	_ time.Time,
) error {
	r.deadLetter = append(r.deadLetter, id)

	return nil
}

func (r *runnerTestRepository) EnqueueUnique(
	context.Context,
	Job,
) (bool, error) {
	return true, nil
}

func (r *runnerTestRepository) Replay(
	_ context.Context,
	id string,
	_ time.Time,
) error {
	r.replayed = append(r.replayed, id)

	return nil
}

type runnerTestClock struct{ now time.Time }

func (c runnerTestClock) Now() time.Time { return c.now }

func TestRunnerRetriesThenDeadLettersWithoutInfiniteLoop(t *testing.T) {
	repository := &runnerTestRepository{claimed: []Job{
		{ID: "mail-1", Kind: "mail", Status: StatusSending, Attempts: 1},
		{ID: "mail-1", Kind: "mail", Status: StatusSending, Attempts: 3},
	}}
	runner := NewRunner(
		repository,
		runnerTestClock{now: time.Date(2026, 8, 18, 10, 0, 0, 0, time.UTC)},
	)
	runner.Register(
		"mail",
		func(context.Context, Job) error { return errors.New("smtp unavailable") },
	)

	if err := runner.ExecuteOnce(context.Background()); err != nil {
		t.Fatalf("first execution should persist the retry: %v", err)
	}

	if err := runner.ExecuteOnce(context.Background()); err != nil {
		t.Fatalf("terminal execution should persist dead letter: %v", err)
	}

	if len(repository.failed) != 1 || repository.failed[0] != "mail-1" {
		t.Fatalf("failed jobs = %v, want one bounded retry", repository.failed)
	}

	if len(repository.deadLetter) != 1 || repository.deadLetter[0] != "mail-1" {
		t.Fatalf(
			"dead letters = %v, want one terminal dead letter",
			repository.deadLetter,
		)
	}
}

func TestRunnerReplayDelegatesWithoutExecutingHandler(t *testing.T) {
	repository := &runnerTestRepository{}
	runner := NewRunner(repository, runnerTestClock{now: time.Now().UTC()})
	called := 0

	runner.Register("mail", func(context.Context, Job) error {
		called++

		return nil
	})

	if err := runner.Replay(context.Background(), "mail-1"); err != nil {
		t.Fatal(err)
	}

	if called != 0 || len(repository.replayed) != 1 ||
		repository.replayed[0] != "mail-1" {
		t.Fatalf(
			"replay executed handler or was not persisted: called=%d replayed=%v",
			called,
			repository.replayed,
		)
	}
}

func TestRunnerReportsTheOutcomeOfEachAttempt(t *testing.T) {
	runner := NewRunner(
		&runnerTestRepository{claimed: []Job{
			{ID: "1", Kind: "mail", Status: StatusSending, Attempts: 1},
			{ID: "2", Kind: "mail", Status: StatusSending, Attempts: 3},
			{ID: "3", Kind: "sync", Status: StatusSending, Attempts: 1},
			{ID: "4", Kind: "removed-kind", Status: StatusSending, Attempts: 1},
		}},
		runnerTestClock{now: time.Date(2026, 8, 18, 10, 0, 0, 0, time.UTC)},
	)
	runner.Register("mail", func(context.Context, Job) error { return errors.New("smtp unavailable") })
	runner.Register("sync", func(context.Context, Job) error { return nil })

	if kinds := strings.Join(runner.Kinds(), " "); kinds != "mail sync" {
		t.Fatalf("kinds = %s", kinds)
	}

	var observed []string

	runner.SetObserver(func(kind, outcome string) { observed = append(observed, kind+":"+outcome) })

	for range 4 {
		if err := runner.ExecuteOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}

	if got := strings.Join(observed, " "); got != "mail:retried mail:dead_letter sync:succeeded unknown:retried" {
		t.Fatalf("observed = %s", got)
	}
}
