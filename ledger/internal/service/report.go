package service

import (
	"context"
	"log"
	"sync"
	"time"

	"ledger/internal/domain"
)

func (s *ledger) GetReportSummary(ctx context.Context, from, to time.Time) ([]domain.CategoryTotal, error) {
	if err := domain.ValidateReportRange(from, to); err != nil {
		return nil, &ValidationError{err: err}
	}

	stopHeartbeat := startReportHeartbeat(ctx)
	defer func() {
		stopHeartbeat()
		if err := ctx.Err(); err != nil {
			log.Printf("report summary canceled: %v", err)
		}
	}()

	work, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	categories, err := s.expenses.ListExpenseCategories(work, from, to)
	if err := work.Err(); err != nil {
		return nil, err
	}
	if err != nil {
		return nil, err
	}

	totals := make([]domain.CategoryTotal, len(categories))
	var wg sync.WaitGroup
	for i, category := range categories {
		if work.Err() != nil {
			break
		}
		wg.Go(func() {
			if work.Err() != nil {
				return
			}
			total, err := s.expenses.SumExpensesForPeriod(work, category, from, to)
			if err != nil {
				cancel(err)
				return
			}
			totals[i] = domain.CategoryTotal{Category: category, Total: total}
		})
	}
	wg.Wait()
	if err := context.Cause(work); err != nil {
		return nil, err
	}
	return totals, nil
}

func startReportHeartbeat(ctx context.Context) func() {
	ctx, cancel := context.WithCancel(ctx)
	// отдельный канал гарантирующий, что горутина закончила выполнение
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				log.Print("report summary in progress")
			}
		}
	}()
	return func() {
		cancel()
		<-done
		log.Print("report summary heartbeat stopped")
	}
}
