package github

import (
	"testing"
	"time"
)

func TestNextCronRunFollowsGitHubSchedules(t *testing.T) {
	after := time.Date(2026, 11, 26, 10, 32, 0, 0, time.UTC) // jeudi

	for _, test := range []struct {
		name string
		cron string
		want time.Time
	}{
		{name: "every 15 minutes", cron: "*/15 * * * *", want: time.Date(2026, 11, 26, 10, 45, 0, 0, time.UTC)},
		{name: "daily at 3:00", cron: "0 3 * * *", want: time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)},
		{name: "weekdays by name", cron: "30 6 * * mon-fri", want: time.Date(2026, 11, 27, 6, 30, 0, 0, time.UTC)},
		{name: "sunday as 7", cron: "0 0 * * 7", want: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)},
		{name: "first of month", cron: "0 12 1 * *", want: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)},
		{name: "day of month or weekday", cron: "0 8 30 * 1", want: time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)},
		{name: "month list", cron: "0 0 1 jan,jul *", want: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
		{name: "offset step", cron: "5/20 10 * * *", want: time.Date(2026, 11, 26, 10, 45, 0, 0, time.UTC)},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, expression, ok := NextCronRun([]string{test.cron}, after)
			if !ok || !got.Equal(test.want) || expression != test.cron {
				t.Fatalf("NextCronRun(%q) = %s %q %v, want %s", test.cron, got, expression, ok, test.want)
			}
		})
	}
}

func TestNextCronRunKeepsEarliestAndIgnoresInvalid(t *testing.T) {
	after := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)

	got, expression, ok := NextCronRun([]string{"bad", "0 12 * * *", "0 11 * * *", "0 0 31 2 *"}, after)
	if !ok || expression != "0 11 * * *" || !got.Equal(time.Date(2026, 11, 26, 11, 0, 0, 0, time.UTC)) {
		t.Fatalf("earliest = %s %q %v", got, expression, ok)
	}

	if _, _, ok := NextCronRun([]string{"0 0 31 2 *", "61 * * * *"}, after); ok {
		t.Fatal("an impossible or invalid schedule has no next run")
	}
}

func TestWorkflowCronSchedulesReadsScheduleEntries(t *testing.T) {
	content := `name: Coverage
on:
  push:
    branches: [main]
  schedule:
    - cron: '0 3 * * *'   # nightly
    - cron: "*/30 9-17 * * 1-5"
    - cron: not a cron
jobs:
  test:
    runs-on: ubuntu-latest
`

	got := WorkflowCronSchedules(content)
	if len(got) != 2 || got[0] != "0 3 * * *" || got[1] != "*/30 9-17 * * 1-5" {
		t.Fatalf("schedules = %#v", got)
	}
}
