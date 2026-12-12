package service

import (
	"context"
	"time"

	"ledger/internal/domain"
)

func (s *ledger) GetReportSummary(ctx context.Context, from, to time.Time) ([]domain.CategoryTotal, error) {
	if err := domain.ValidateReportRange(from, to); err != nil {
		return nil, &ValidationError{err: err}
	}
	return s.expenses.SummarizeExpenses(ctx, from, to)
}
