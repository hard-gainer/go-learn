package domain

import (
	"errors"
	"time"
)

var ErrInvalidReportRange = errors.New("report start date must not be after end date")

func ValidateReportRange(from, to time.Time) error {
	if from.Format(time.DateOnly) > to.Format(time.DateOnly) {
		return ErrInvalidReportRange
	}
	return nil
}

type Report struct {
	Total      float64           `json:"total_expenses"`
	Categories []CategorySummary `json:"categories"`
}

type CategorySummary struct {
	Category          string   `json:"category"`
	Spent             float64  `json:"spent"`
	Budget            *float64 `json:"budget"`
	BudgetUsedPercent *float64 `json:"budget_used_percent"`
}
