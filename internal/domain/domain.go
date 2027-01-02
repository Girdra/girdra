package domain

import (
	"errors"
	"strings"
	"time"

	"go.girdra.dev/girdra/internal/message"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrInvalid           = errors.New("invalid entity")
	ErrArchived          = errors.New("entity is archived")
	ErrNotArchived       = errors.New("entity is not archived")
	ErrInvalidTransition = errors.New("invalid status transition")
	ErrOverflow          = errors.New("integer overflow")
	// ErrForbidden means the connected person may not do this in the household.
	ErrForbidden = errors.New("forbidden")
	// ErrRateLimited is returned when an identity or an address asks too often.
	ErrRateLimited = errors.New("rate limited")
)

type Archive struct {
	ArchivedAt *time.Time `json:"archivedAt,omitempty"`
}

func (a Archive) IsArchived() bool { return a.ArchivedAt != nil }

func (a *Archive) ArchiveAt(at time.Time) error {
	if a.IsArchived() {
		return ErrArchived
	}

	at = at.UTC()
	a.ArchivedAt = &at

	return nil
}

func (a *Archive) Restore() error {
	if !a.IsArchived() {
		return ErrNotArchived
	}

	a.ArchivedAt = nil

	return nil
}

type Clock interface{ Now() time.Time }

type UTCClock struct{}

func (UTCClock) Now() time.Time { return time.Now().UTC() }

func RequireText(field, value string) error {
	if value == "" {
		return message.FieldRequired.As(ErrInvalid, "field", field)
	}

	return nil
}

func RequireNonNegative(field string, value int64) error {
	if value < 0 {
		return message.FieldNegative.As(ErrInvalid, "field", field)
	}

	return nil
}

// RoundedDiv rounds numerator/denominator to the nearest integer, ties away from zero.
// denominator must be positive. It is the single rounding point for money-path integer
// division: no float64 anywhere in a monetary calculation (see AGENTS.md).
func RoundedDiv(numerator, denominator int64) int64 {
	quotient := numerator / denominator

	remainder := numerator % denominator
	if remainder == 0 {
		return quotient
	}

	if remainder > 0 && remainder >= denominator-remainder {
		return quotient + 1
	}

	if remainder < 0 && -remainder >= denominator+remainder {
		return quotient - 1
	}

	return quotient
}

var sentinelCodes = []struct {
	sentinel error
	code     message.Code
}{
	{ErrInvalid, message.InvalidData},
	{ErrArchived, message.Archived},
	{ErrNotArchived, message.NotArchived},
	{ErrInvalidTransition, message.InvalidTransition},
	{ErrNotFound, message.NotFound},
	{ErrConflict, message.Conflict},
	{ErrOverflow, message.ValueTooLarge},
	{ErrForbidden, message.Forbidden},
}

// Detail returns the code and text of err for a person. A bare sentinel gets its generic code;
// additional free-form detail uses the explicit server_detail code and its detail parameter.
// Errors already carrying a code keep it.
func Detail(err error) message.Detail {
	detail := message.DetailOf(err)
	if detail.Code != "" || err == nil {
		return detail
	}

	for _, entry := range sentinelCodes {
		if errors.Is(err, entry.sentinel) {
			if text := withoutSentinels(detail.Message); text != "" {
				detail.Code = message.ServerDetail.ID()
				detail.Message = text
				detail.Params = map[string]string{"detail": text}
			} else {
				detail.Code = entry.code.ID()
				detail.Message = entry.code.Text()
			}

			break
		}
	}

	return detail
}

func withoutSentinels(text string) string {
	kept := make([]string, 0, 1)

	for line := range strings.SplitSeq(text, "\n") {
		for _, entry := range sentinelCodes {
			line = strings.TrimPrefix(line, entry.sentinel.Error()+": ")
			if line == entry.sentinel.Error() {
				line = ""
			}
		}

		if line = strings.TrimSpace(line); line != "" {
			kept = append(kept, line)
		}
	}

	return strings.Join(kept, "; ")
}
