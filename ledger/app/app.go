package app

import (
	"context"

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

func New(ctx context.Context) (Service, func() error, error) {
	pool, err := db.Open(ctx)
	if err != nil {
		return nil, nil, err
	}
	repository := pg.New(pool)
	return service.New(repository, repository, repository), pool.Close, nil
}
