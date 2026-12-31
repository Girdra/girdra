package domain

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestArchiveLifecycle(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))

	var archive Archive
	if err := archive.ArchiveAt(at); err != nil {
		t.Fatal(err)
	}

	if archive.ArchivedAt.Location() != time.UTC {
		t.Fatal("archive timestamp is not UTC")
	}

	if err := archive.ArchiveAt(at); !errors.Is(err, ErrArchived) {
		t.Fatalf("got %v", err)
	}

	if err := archive.Restore(); err != nil {
		t.Fatal(err)
	}

	if err := archive.Restore(); !errors.Is(err, ErrNotArchived) {
		t.Fatalf("got %v", err)
	}
}

func TestRoundedDiv(t *testing.T) {
	tests := []struct {
		name                         string
		numerator, denominator, want int64
	}{
		{"exact division", 100, 4, 25},
		{"positive rounds half away from zero", 3, 2, 2},
		{"negative rounds half away from zero", -3, 2, -2},
		{"positive rounds down below half", 5, 4, 1},
		{"positive rounds up above half", 7, 4, 2},
		{"zero numerator", 0, 5, 0},
		{
			"max int does not overflow while rounding",
			math.MaxInt64,
			2,
			math.MaxInt64/2 + 1,
		},
		{
			"min int does not overflow while rounding",
			math.MinInt64,
			2,
			math.MinInt64 / 2,
		},
		{"large money-path values", 100_000 * 870_700, 1_000_000, 87_070},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RoundedDiv(tt.numerator, tt.denominator); got != tt.want {
				t.Fatalf(
					"RoundedDiv(%d, %d) = %d, want %d",
					tt.numerator,
					tt.denominator,
					got,
					tt.want,
				)
			}
		})
	}
}
