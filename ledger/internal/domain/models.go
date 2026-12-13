package domain

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
)

var RequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

type Transaction struct {
	RequestID   string
	ID          int
	Amount      float64
	Category    string
	Description string
	Date        time.Time
}

type Budget struct {
	Category string
	Limit    float64
}

type CategoryTotal struct {
	Category string  `json:"category"`
	Total    float64 `json:"total"`
}

func (t *Transaction) Validate() error {
	var errs []error
	if t.Amount <= 0 || math.IsNaN(t.Amount) || math.IsInf(t.Amount, 0) {
		errs = append(errs, errors.New("amount must be a positive number"))
	}
	if !validText(t.Category, 250) {
		errs = append(errs, errors.New("category must contain 1–250 bytes of text"))
	}
	if !validText(t.Description, 2000) {
		errs = append(errs, errors.New("description must contain 1–2000 bytes of text"))
	}
	if t.RequestID != "" && !RequestIDPattern.MatchString(t.RequestID) {
		errs = append(errs, errors.New("invalid request_id"))
	}
	return errors.Join(errs...)
}

func (b *Budget) Validate() error {
	var errs []error
	if b.Limit <= 0 || math.IsNaN(b.Limit) || math.IsInf(b.Limit, 0) {
		errs = append(errs, errors.New("limit must be a positive number"))
	}
	if !validText(b.Category, 250) {
		errs = append(errs, errors.New("category must contain 1–250 bytes of text"))
	}
	return errors.Join(errs...)
}

func validText(value string, limit int) bool {
	return len(value) <= limit && strings.TrimSpace(value) != "" && !strings.ContainsRune(value, 0)
}
