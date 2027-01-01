package productivity

import (
	"errors"
	"math"
	"testing"

	"go.girdra.dev/girdra/internal/domain"
)

func TestItemPrefixAndPublicID(t *testing.T) {
	t.Parallel()

	for _, prefix := range []string{"HS", "JWT", "A2", "LONGPREFIX"} {
		if err := ValidateItemPrefix(prefix); err != nil {
			t.Errorf("%s: %v", prefix, err)
		}
	}

	for _, prefix := range []string{"", "A", "jwt", "HS-", "2HS", "HS_1", "LONGPREFIX1", "H S"} {
		if ValidateItemPrefix(prefix) == nil {
			t.Errorf("accepted invalid prefix %q", prefix)
		}
	}

	for input, want := range map[string]string{
		"jwt-12": "JWT-12", "hs-798": "HS-798",
		"JWT-012": "", "JWT-0": "", "X-1": "", "JWT_12": "",
	} {
		if got := NormalizeItemPublicID(input); got != want {
			t.Errorf("NormalizeItemPublicID(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseItemPublicIDRequiresCanonicalBoundedNumbers(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		value  string
		prefix string
		number int64
	}{
		{"HS-1", "HS", 1},
		{"TASK-42", "TASK", 42},
		{"A2-9223372036854775807", "A2", math.MaxInt64},
	} {
		prefix, number, err := ParseItemPublicID(test.value)
		if err != nil || prefix != test.prefix || number != test.number {
			t.Errorf("ParseItemPublicID(%q) = %q, %d, %v", test.value, prefix, number, err)
		}
	}

	for _, value := range []string{
		"", "hs-1", " HS-1", "HS-0", "HS-01", "HS--1", "HS-9223372036854775808",
	} {
		if _, _, err := ParseItemPublicID(value); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("ParseItemPublicID(%q) error = %v, want invalid", value, err)
		}
	}
}
