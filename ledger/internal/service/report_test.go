package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"ledger/internal/domain"
)

type blockingExpenses struct {
	domain.ExpenseRepository
	started chan string
	stopped chan string
}

func (r blockingExpenses) ListExpenseCategories(context.Context, time.Time, time.Time) ([]string, error) {
	return []string{"food", "travel"}, nil
}

func (r blockingExpenses) SumExpensesForPeriod(ctx context.Context, category string, _, _ time.Time) (float64, error) {
	r.started <- category
	<-ctx.Done()
	r.stopped <- category
	return 0, ctx.Err()
}

func TestGetReportSummaryRunsConcurrentWorkersAndWaitsForCancellation(t *testing.T) {
	repo := blockingExpenses{started: make(chan string, 2), stopped: make(chan string, 2)}
	svc := New(nil, repo, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		date := time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)
		_, err := svc.GetReportSummary(ctx, date, date)
		finished <- err
	}()

	started := make(map[string]bool)
	for range 2 {
		select {
		case category := <-repo.started:
			started[category] = true
		case <-ctx.Done():
			t.Fatal("both category workers must start while the queries are blocked")
		}
	}
	if !started["food"] || !started["travel"] {
		t.Fatalf("started categories = %v, want food and travel", started)
	}
	cancel()

	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) || len(repo.stopped) != 2 {
			t.Fatalf("summary error = %v, stopped workers = %d, want cancellation and 2 stopped workers", err, len(repo.stopped))
		}
	case <-time.After(time.Second):
		t.Fatal("report did not finish after cancellation")
	}
}
