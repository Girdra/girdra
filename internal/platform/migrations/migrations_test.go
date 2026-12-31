package migrations

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type memoryStore struct {
	mu        sync.Mutex
	unknown   bool
	version   int
	recorded  bool
	held      bool
	renewErr  error
	failed    []int
	releases  int
	ensuredAt int
}

func (s *memoryStore) Ensure(_ context.Context, version int) error {
	if s.unknown {
		return ErrUnknownDatabase
	}

	if !s.recorded {
		s.version, s.recorded, s.ensuredAt = version, true, version
	}

	return nil
}
func (s *memoryStore) Version(context.Context) (int, error) { return s.version, nil }
func (s *memoryStore) Acquire(context.Context) (Lease, error) {
	if s.held {
		return "", errors.New("held")
	}

	s.held = true

	return "lease", nil
}

func (s *memoryStore) Renew(context.Context, Lease) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.renewErr
}

func (s *memoryStore) Release(context.Context, Lease) error {
	s.held = false
	s.releases++

	return nil
}
func (s *memoryStore) MarkStarted(context.Context, Lease, int, string) error { return nil }
func (s *memoryStore) MarkFailed(_ context.Context, _ Lease, version int, _ string, _ error) error {
	s.failed = append(s.failed, version)

	return nil
}

func (s *memoryStore) SetVersion(_ context.Context, _ Lease, version int) error {
	s.version = version

	return nil
}

func recording(calls *[]int, versions ...int) []Migration {
	result := make([]Migration, 0, len(versions))
	for _, version := range versions {
		result = append(result, Migration{Version: version, Name: "test", Up: func(context.Context) error {
			*calls = append(*calls, version)

			return nil
		}})
	}

	return result
}

func run(t *testing.T, store *memoryStore, migrations []Migration) error {
	t.Helper()

	runner, err := NewRunner(store, migrations)
	if err != nil {
		t.Fatal(err)
	}

	return runner.Run(context.Background())
}

func TestEmptyDatabaseStartsAtLatestVersionWithoutReplay(t *testing.T) {
	var calls []int

	store := &memoryStore{}
	if err := run(t, store, recording(&calls, Baseline+1, Baseline+2)); err != nil {
		t.Fatal(err)
	}

	if store.version != Baseline+2 || len(calls) != 0 || store.releases != 1 {
		t.Fatalf("version=%d calls=%v releases=%d", store.version, calls, store.releases)
	}
}

func TestExistingDatabaseRunsOnlyMissingMigrations(t *testing.T) {
	var calls []int

	store := &memoryStore{recorded: true, version: Baseline + 1}
	if err := run(t, store, recording(&calls, Baseline+1, Baseline+2, Baseline+3)); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(calls, []int{Baseline + 2, Baseline + 3}) || store.version != Baseline+3 {
		t.Fatalf("version=%d calls=%v", store.version, calls)
	}
}

func TestUnsupportedDatabasesAreRefused(t *testing.T) {
	for name, test := range map[string]struct {
		store *memoryStore
		want  error
	}{
		"unknown data": {&memoryStore{unknown: true}, ErrUnknownDatabase},
		"too old":      {&memoryStore{recorded: true, version: Baseline - 1}, ErrUnsupportedVersion},
		"never run":    {&memoryStore{recorded: true}, ErrUnsupportedVersion},
		"too recent":   {&memoryStore{recorded: true, version: Baseline + 2}, ErrUnsupportedVersion},
	} {
		t.Run(name, func(t *testing.T) {
			var calls []int
			if err := run(t, test.store, recording(&calls, Baseline+1)); !errors.Is(err, test.want) {
				t.Fatalf("got %v, want %v", err, test.want)
			}

			if len(calls) != 0 || test.store.held {
				t.Fatalf("calls=%v held=%v", calls, test.store.held)
			}
		})
	}
}

func TestFailedMigrationIsRecordedThenRetried(t *testing.T) {
	broken := true
	store := &memoryStore{recorded: true, version: Baseline}
	migrations := []Migration{{Version: Baseline + 1, Name: "flaky", Up: func(context.Context) error {
		if broken {
			return errors.New("boom")
		}

		return nil
	}}}

	err := run(t, store, migrations)
	if err == nil || !strings.Contains(err.Error(), "boom") || !slices.Equal(store.failed, []int{Baseline + 1}) {
		t.Fatalf("err=%v failed=%v", err, store.failed)
	}

	if store.version != Baseline || store.held {
		t.Fatalf("version=%d held=%v", store.version, store.held)
	}

	broken = false

	if err = run(t, store, migrations); err != nil || store.version != Baseline+1 {
		t.Fatalf("err=%v version=%d", err, store.version)
	}
}

func TestLostLeaseStopsTheRun(t *testing.T) {
	store := &memoryStore{recorded: true, version: Baseline, renewErr: errors.New("lease lost")}

	runner, err := NewRunner(
		store,
		[]Migration{{Version: Baseline + 1, Name: "slow", Up: func(ctx context.Context) error {
			<-ctx.Done()

			return ctx.Err()
		}}},
	)
	if err != nil {
		t.Fatal(err)
	}

	runner.renewInterval = time.Millisecond

	if err = runner.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "lease lost") {
		t.Fatalf("got %v", err)
	}

	if store.version != Baseline {
		t.Fatalf("version=%d", store.version)
	}
}

func TestRunnerRejectsGapsAndIncompleteMigrations(t *testing.T) {
	up := func(context.Context) error { return nil }
	for _, migrations := range [][]Migration{
		{{Version: Baseline + 2, Name: "gap", Up: up}},
		{{Version: Baseline + 1, Up: up}},
		{{Version: Baseline + 1, Name: "nothing to run"}},
	} {
		if _, err := NewRunner(&memoryStore{}, migrations); err == nil {
			t.Fatalf("accepted %+v", migrations)
		}
	}
}
