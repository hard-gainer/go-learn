package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"ledger/internal/domain"
)

type cancelImportWriter struct {
	blocked chan struct{}
	stopped chan struct{}
}

func (w cancelImportWriter) WriteCategory(ctx context.Context, category string, _ func(domain.BudgetRepository, domain.ExpenseRepository) error) error {
	if category == "blocked" {
		close(w.blocked)
		<-ctx.Done()
		close(w.stopped)
		return ctx.Err()
	}
	return nil
}

func TestImportTransactionsReturnsCompletedResultsAfterCancellation(t *testing.T) {
	writer := cancelImportWriter{blocked: make(chan struct{}), stopped: make(chan struct{})}
	svc := New(nil, nil, writer)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	transactions := []domain.Transaction{
		{Category: "invalid", Description: "invalid amount"},
		{Category: "accepted", Amount: 1, Description: "test expense", Date: time.Now()},
		{Category: "blocked", Amount: 1, Description: "test expense", Date: time.Now()},
		{Category: "pending", Amount: 1, Description: "test expense", Date: time.Now()},
	}
	type result struct {
		summary domain.ImportSummary
		err     error
	}
	finished := make(chan result, 1)
	go func() {
		summary, err := svc.ImportTransactions(ctx, transactions, 1)
		finished <- result{summary: summary, err: err}
	}()

	select {
	case <-writer.blocked:
		cancel()
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not reach the blocked write")
	}
	select {
	case got := <-finished:
		if !errors.Is(got.err, context.Canceled) || got.summary.Accepted != 1 || got.summary.Rejected != 1 ||
			len(got.summary.Errors) != 1 || got.summary.Errors[0].Index != 0 {
			t.Fatalf("import result = %+v, want one accepted, one rejected and a cancellation error", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("import did not finish after cancellation")
	}
	select {
	case <-writer.stopped:
	default:
		t.Fatal("import returned before the worker stopped")
	}
}
