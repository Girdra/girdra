package domain

import (
	"errors"
	"math"
	"math/big"
)

// MulDivChecked computes (a*b)/div with truncation toward zero and rejects
// division by zero or results outside the signed int64 range.
func MulDivChecked(a, b, div int64) (int64, error) {
	if div == 0 {
		return 0, errors.Join(ErrInvalid, errors.New("division by zero"))
	}

	product := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))

	quotient := new(big.Int).Quo(product, big.NewInt(div))
	if !quotient.IsInt64() {
		return 0, ErrOverflow
	}

	return quotient.Int64(), nil
}

// MulDivRoundedChecked computes (a*b)/div rounded to the nearest integer,
// with ties away from zero, while rejecting overflow.
func MulDivRoundedChecked(a, b, div int64) (int64, error) {
	if div <= 0 {
		return 0, errors.Join(
			ErrInvalid,
			errors.New("divisor must be positive"),
		)
	}

	product := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	divisor := big.NewInt(div)
	quotient, remainder := new(big.Int), new(big.Int)

	quotient.QuoRem(product, divisor, remainder)

	if remainder.Sign() != 0 {
		absRemainder := new(big.Int).Abs(remainder)

		twiceRemainder := new(big.Int).Lsh(absRemainder, 1)
		if twiceRemainder.Cmp(divisor) >= 0 {
			if product.Sign() < 0 {
				quotient.Sub(quotient, big.NewInt(1))
			} else {
				quotient.Add(quotient, big.NewInt(1))
			}
		}
	}

	if !quotient.IsInt64() {
		return 0, ErrOverflow
	}

	return quotient.Int64(), nil
}

// Mul3DivRoundedChecked computes (a*b*c)/div rounded to the nearest integer,
// with ties away from zero, while rejecting overflow.
func Mul3DivRoundedChecked(a, b, c, div int64) (int64, error) {
	if div <= 0 {
		return 0, errors.Join(
			ErrInvalid,
			errors.New("divisor must be positive"),
		)
	}

	product := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	product.Mul(product, big.NewInt(c))
	divisor := big.NewInt(div)
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(product, divisor, remainder)

	if remainder.Sign() != 0 {
		twiceRemainder := new(big.Int).Lsh(new(big.Int).Abs(remainder), 1)
		if twiceRemainder.Cmp(divisor) >= 0 {
			if product.Sign() < 0 {
				quotient.Sub(quotient, big.NewInt(1))
			} else {
				quotient.Add(quotient, big.NewInt(1))
			}
		}
	}

	if !quotient.IsInt64() {
		return 0, ErrOverflow
	}

	return quotient.Int64(), nil
}

// AddChecked returns a+b when it fits in int64.
func AddChecked(a, b int64) (int64, error) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, ErrOverflow
	}

	return a + b, nil
}
