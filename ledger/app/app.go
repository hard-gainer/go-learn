package app

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"ledger/internal/cache"
	"ledger/internal/report"

	"ledger/internal/db"
	"ledger/internal/domain"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
)

type Service = service.Service
type Budget = domain.Budget
type Transaction = domain.Transaction
type CategoryTotal = domain.CategoryTotal
type ImportSummary = domain.ImportSummary
type ImportFailure = domain.ImportFailure
type ValidationError = service.ValidationError

var (
	ErrBudgetExceeded    = service.ErrBudgetExceeded
	ErrRequestIDConflict = service.ErrRequestIDConflict
)

type Application struct {
	Service
	Reports *report.DetailedService
}

func New(ctx context.Context) (*Application, func() error, error) {
	ttl := 30 * time.Second
	if value := os.Getenv("REPORT_CACHE_TTL"); value != "" {
		var err error
		ttl, err = time.ParseDuration(value)
		if err != nil || ttl <= 0 {
			return nil, nil, errors.New("REPORT_CACHE_TTL must be a positive duration")
		}
	}
	pool, err := db.Open(ctx)
	if err != nil {
		return nil, nil, err
	}
	redis, err := cache.Open(ctx)
	if err != nil {
		log.Printf("Ledger Redis cache unavailable: %v", err)
	} else {
		log.Print("Ledger connected to Redis")
	}
	repository := pg.New(pool)
	application := &Application{
		Service: cache.WithBudgetLists(service.New(repository, repository, repository), redis),
		Reports: report.NewDetailed(repository, redis, ttl),
	}
	closeResources := func() error {
		if redis != nil {
			return errors.Join(redis.Close(), pool.Close())
		}
		return pool.Close()
	}
	return application, closeResources, nil
}
