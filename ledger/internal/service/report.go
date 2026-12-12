package service

import (
	"context"
	"sync"
	"time"

	"ledger/internal/domain"
)

func (s *ledger) GetReportSummary(ctx context.Context, from, to time.Time) ([]domain.CategoryTotal, error) {
	if err := domain.ValidateReportRange(from, to); err != nil {
		return nil, &ValidationError{err: err}
	}

	categories, err := s.expenses.ListExpenseCategories(ctx, from, to)
	if err != nil {
		return nil, err
	}

	totals := make([]domain.CategoryTotal, len(categories))
	queryErrors := make([]error, len(categories))
	var wg sync.WaitGroup
	for i, category := range categories {
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			if ctx.Err() != nil {
				return
			}
			total, err := s.expenses.SumExpensesForPeriod(ctx, category, from, to)
			if err != nil {
				queryErrors[i] = err
				return
			}
			totals[i] = domain.CategoryTotal{Category: category, Total: total}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, err := range queryErrors {
		if err != nil {
			return nil, err
		}
	}
	return totals, nil
}
