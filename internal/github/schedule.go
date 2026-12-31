package github

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// cronSearchHorizon bounds the search of the next occurrence: a GitHub
// schedule that does not fire within a year (31 February…) has no next run.
const cronSearchHorizon = 366 * 24 * time.Hour

// cronSchedule is one parsed POSIX cron expression, as accepted by GitHub
// Actions `on.schedule[].cron` (five fields, always evaluated in UTC).
type cronSchedule struct {
	minutes, hours, days, months, weekdays map[int]bool
	anyDay, anyWeekday                     bool
}

var cronMonthNames = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
}

var cronWeekdayNames = map[string]int{
	"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
}

func parseCronField(value string, low, high int, names map[string]int) (map[int]bool, bool, error) {
	result := make(map[int]bool)
	wildcard := false

	for part := range strings.SplitSeq(strings.ToLower(value), ",") {
		step := 1

		if base, rawStep, ok := strings.Cut(part, "/"); ok {
			parsed, err := strconv.Atoi(rawStep)
			if err != nil || parsed < 1 {
				return nil, false, fmt.Errorf("invalid cron step %q", part)
			}

			part, step = base, parsed
		}

		start, end := low, high

		switch {
		case part == "*":
			wildcard = wildcard || step == 1
		case strings.Contains(part, "-"):
			rawStart, rawEnd, _ := strings.Cut(part, "-")

			var err error
			if start, err = cronValue(rawStart, names); err != nil {
				return nil, false, err
			}

			if end, err = cronValue(rawEnd, names); err != nil {
				return nil, false, err
			}
		default:
			parsed, err := cronValue(part, names)
			if err != nil {
				return nil, false, err
			}

			start = parsed
			if step == 1 {
				end = parsed
			}
		}

		if start < low || end > high || start > end {
			return nil, false, fmt.Errorf("cron value out of range %q", part)
		}

		for current := start; current <= end; current += step {
			result[current] = true
		}
	}

	return result, wildcard, nil
}

func cronValue(value string, names map[string]int) (int, error) {
	if named, ok := names[value]; ok {
		return named, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid cron value %q", value)
	}

	return parsed, nil
}

func parseCron(expression string) (cronSchedule, error) {
	fields := strings.Fields(expression)
	if len(fields) != 5 {
		return cronSchedule{}, fmt.Errorf("cron %q must have five fields", expression)
	}

	var (
		schedule cronSchedule
		err      error
	)

	if schedule.minutes, _, err = parseCronField(fields[0], 0, 59, nil); err != nil {
		return cronSchedule{}, err
	}

	if schedule.hours, _, err = parseCronField(fields[1], 0, 23, nil); err != nil {
		return cronSchedule{}, err
	}

	if schedule.days, schedule.anyDay, err = parseCronField(fields[2], 1, 31, nil); err != nil {
		return cronSchedule{}, err
	}

	if schedule.months, _, err = parseCronField(fields[3], 1, 12, cronMonthNames); err != nil {
		return cronSchedule{}, err
	}

	if schedule.weekdays, schedule.anyWeekday, err = parseCronField(fields[4], 0, 7, cronWeekdayNames); err != nil {
		return cronSchedule{}, err
	}

	if schedule.weekdays[7] {
		schedule.weekdays[0] = true
	}

	return schedule, nil
}

// matchesDay follows the POSIX rule: when both the day of month and the day
// of week are restricted, a day matching either of them fires.
func (s cronSchedule) matchesDay(value time.Time) bool {
	day, weekday := s.days[value.Day()], s.weekdays[int(value.Weekday())]

	switch {
	case s.anyDay && s.anyWeekday:
		return true
	case s.anyDay:
		return weekday
	case s.anyWeekday:
		return day
	default:
		return day || weekday
	}
}

func (s cronSchedule) next(after time.Time) (time.Time, bool) {
	current := after.UTC().Truncate(time.Minute).Add(time.Minute)
	limit := current.Add(cronSearchHorizon)

	for current.Before(limit) {
		if !s.months[int(current.Month())] || !s.matchesDay(current) {
			current = time.Date(current.Year(), current.Month(), current.Day()+1, 0, 0, 0, 0, time.UTC)

			continue
		}

		if !s.hours[current.Hour()] {
			current = current.Truncate(time.Hour).Add(time.Hour)

			continue
		}

		if s.minutes[current.Minute()] {
			return current, true
		}

		current = current.Add(time.Minute)
	}

	return time.Time{}, false
}

// NextCronRun returns the first occurrence strictly after `after` of any of
// the cron expressions, with the expression that fires. Invalid expressions
// are ignored: GitHub rejects them too.
func NextCronRun(expressions []string, after time.Time) (time.Time, string, bool) {
	var (
		best       time.Time
		expression string
	)

	for _, raw := range expressions {
		schedule, err := parseCron(raw)
		if err != nil {
			continue
		}

		value, ok := schedule.next(after)
		if ok && (best.IsZero() || value.Before(best)) {
			best, expression = value, strings.TrimSpace(raw)
		}
	}

	return best, expression, !best.IsZero()
}

// WorkflowCronSchedules extracts the `cron:` entries of a workflow file. The
// workflow syntax only allows them under `on.schedule`, so a line scan is
// enough and avoids a YAML dependency for one key.
func WorkflowCronSchedules(content string) []string {
	result := make([]string, 0)
	scanner := bufio.NewScanner(strings.NewReader(content))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		line = strings.TrimSpace(strings.TrimPrefix(line, "-"))

		value, ok := strings.CutPrefix(line, "cron:")
		if !ok {
			continue
		}

		if comment := strings.Index(value, " #"); comment >= 0 {
			value = value[:comment]
		}

		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, err := parseCron(value); err == nil {
			result = append(result, value)
		}
	}

	return result
}
