package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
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
		return fmt.Errorf("%w: %s is required", ErrInvalid, field)
	}

	return nil
}

func RequireNonNegative(field string, value int64) error {
	if value < 0 {
		return fmt.Errorf("%w: %s must be non-negative", ErrInvalid, field)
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

var sentinelMessages = []struct {
	sentinel error
	fallback string
}{
	{ErrInvalid, "Les données saisies sont invalides."},
	{ErrArchived, "Cet élément est archivé."},
	{ErrNotArchived, "Cet élément n’est pas archivé."},
	{ErrInvalidTransition, "Ce changement de statut n’est pas possible."},
	{ErrNotFound, "Élément introuvable."},
	{ErrConflict, "Cet élément a été modifié ailleurs."},
	{ErrOverflow, "Cette valeur est trop grande."},
}

// UserMessage returns the text of err meant for a person. The technical sentinel that
// classifies an error ("invalid entity: …", "entity is archived") is dropped, and an
// error made only of sentinels becomes one short French sentence.
func UserMessage(err error) string {
	if err == nil {
		return ""
	}

	kept := make([]string, 0, 1)

	for line := range strings.SplitSeq(err.Error(), "\n") {
		for _, entry := range sentinelMessages {
			line = strings.TrimPrefix(line, entry.sentinel.Error()+": ")
			if line == entry.sentinel.Error() {
				line = ""
			}
		}

		if line = strings.TrimSpace(line); line != "" {
			kept = append(kept, line)
		}
	}

	if len(kept) > 0 {
		return strings.Join(kept, " ; ")
	}

	for _, entry := range sentinelMessages {
		if errors.Is(err, entry.sentinel) {
			return entry.fallback
		}
	}

	return err.Error()
}
