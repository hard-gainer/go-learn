package domain

import (
	"errors"
	"math/big"
	"strconv"
)

func AmountCents(amount float64) (int64, error) {
	decimal, ok := new(big.Rat).SetString(strconv.FormatFloat(amount, 'f', -1, 64))
	if !ok {
		return 0, errors.New("amount must be finite")
	}
	decimal.Mul(decimal, big.NewRat(100, 1))
	cents, err := strconv.ParseInt(decimal.FloatString(0), 10, 64)
	const maxAmountCents = 99_999_999_999_999
	if err != nil || cents > maxAmountCents {
		return 0, errors.New("amount exceeds the supported range")
	}
	if cents <= 0 {
		return 0, errors.New("amount must round to at least 0.01")
	}
	return cents, nil
}
