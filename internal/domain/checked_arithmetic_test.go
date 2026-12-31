package domain

import (
	"errors"
	"math"
	"testing"
)

func TestMulDivChecked(t *testing.T) {
	for _, tc := range []struct {
		name      string
		a, b, div int64
		want      int64
	}{
		{name: "positive", a: 3, b: 7, div: 2, want: 10},
		{name: "negative", a: -3, b: 7, div: 2, want: -10},
		{name: "exact max", a: math.MaxInt64, b: 2, div: 2, want: math.MaxInt64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MulDivChecked(tc.a, tc.b, tc.div)
			if err != nil || got != tc.want {
				t.Fatalf(
					"MulDivChecked() = %d, %v; want %d, nil",
					got,
					err,
					tc.want,
				)
			}
		})
	}
}

func TestMul3DivRoundedChecked(t *testing.T) {
	got, err := Mul3DivRoundedChecked(10, 3, 5, 4)
	if err != nil || got != 38 {
		t.Fatalf("Mul3DivRoundedChecked() = %d, %v; want 38, nil", got, err)
	}

	if _, err := Mul3DivRoundedChecked(math.MaxInt64, math.MaxInt64, 2, 1); !errors.Is(
		err,
		ErrOverflow,
	) {
		t.Fatalf("overflow error = %v", err)
	}
}

func TestMulDivCheckedRejectsOverflowAndZeroDivisor(t *testing.T) {
	if _, err := MulDivChecked(math.MaxInt64, 2, 1); !errors.Is(
		err,
		ErrOverflow,
	) {
		t.Fatalf("overflow error = %v", err)
	}

	if _, err := MulDivChecked(1, 1, 0); !errors.Is(err, ErrInvalid) {
		t.Fatalf("zero divisor error = %v", err)
	}
}

func TestAddCheckedRejectsOverflow(t *testing.T) {
	if _, err := AddChecked(math.MaxInt64, 1); !errors.Is(err, ErrOverflow) {
		t.Fatalf("overflow error = %v", err)
	}
}
