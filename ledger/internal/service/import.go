package service

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"

	"ledger/internal/domain"
)

type importJob struct {
	index       int
	transaction domain.Transaction
}

type importResult struct {
	index int
	err   error
}

func (s *ledger) ImportTransactions(ctx context.Context, transactions []domain.Transaction, workerCount int) (domain.ImportSummary, error) {
	if workerCount < 1 {
		return domain.ImportSummary{}, &ValidationError{err: errors.New("worker count must be positive")}
	}

	jobs := make(chan importJob)
	results := make(chan importResult)
	collected := make(chan []domain.ImportFailure, 1)
	var accepted, rejected atomic.Int64
	go func() {
		failures := make([]domain.ImportFailure, 0)
		for result := range results {
			if result.err == nil {
				accepted.Add(1)
				continue
			}
			rejected.Add(1)
			failures = append(failures, domain.ImportFailure{Index: result.index, Err: result.err})
		}
		collected <- failures
	}()

	var wg sync.WaitGroup
	for range min(workerCount, len(transactions)) {
		wg.Go(func() { s.runImportWorker(ctx, jobs, results) })
	}

sendJobs:
	for index, transaction := range transactions {
		select {
		case <-ctx.Done():
			break sendJobs
		case jobs <- importJob{index: index, transaction: transaction}:
		}
	}
	close(jobs)
	wg.Wait()
	close(results)

	failures := <-collected
	slices.SortFunc(failures, func(a, b domain.ImportFailure) int { return cmp.Compare(a.Index, b.Index) })
	return domain.ImportSummary{Accepted: accepted.Load(), Rejected: rejected.Load(), Errors: failures}, ctx.Err()
}

func (s *ledger) runImportWorker(ctx context.Context, jobs <-chan importJob, results chan<- importResult) {
	for {
		select {
		case <-ctx.Done():
			return
		case job, ok := <-jobs:
			if !ok || ctx.Err() != nil {
				return
			}
			_, err := s.AddTransaction(ctx, job.transaction)
			if err != nil && ctx.Err() != nil {
				var invalid *ValidationError
				if !errors.As(err, &invalid) && !errors.Is(err, ErrBudgetExceeded) {
					return
				}
			}
			results <- importResult{index: job.index, err: err}
		}
	}
}
