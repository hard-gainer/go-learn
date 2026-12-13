package service

import (
	"context"
	"errors"
	"math"
	"time"

	"ledger/internal/domain"
)

var (
	ErrBudgetExceeded    = errors.New("budget exceeded")
	ErrRequestIDConflict = errors.New("request_id was already used for a different transaction")
)

type ValidationError struct {
	err error
}

func (e *ValidationError) Error() string { return e.err.Error() }

type Service interface {
	SetBudget(ctx context.Context, budget domain.Budget) error
	ListBudgets(ctx context.Context) ([]domain.Budget, error)
	AddTransaction(ctx context.Context, transaction domain.Transaction) (domain.Transaction, error)
	ImportTransactions(ctx context.Context, transactions []domain.Transaction, workerCount int) (domain.ImportSummary, error)
	ListTransactions(ctx context.Context) ([]domain.Transaction, error)
	ImportCSV(ctx context.Context, raw []byte) (domain.ImportSummary, error)
	ExportCSV(ctx context.Context) ([]byte, error)
	GetReportSummary(ctx context.Context, from, to time.Time) ([]domain.CategoryTotal, error)
}

type ledger struct {
	budgets  domain.BudgetRepository
	expenses domain.ExpenseRepository
	writes   domain.CategoryWriter
}

func New(budgets domain.BudgetRepository, expenses domain.ExpenseRepository, writes domain.CategoryWriter) Service {
	return &ledger{budgets: budgets, expenses: expenses, writes: writes}
}

func (s *ledger) SetBudget(ctx context.Context, budget domain.Budget) error {
	if err := budget.Validate(); err != nil {
		return &ValidationError{err: err}
	}
	cents, err := domain.AmountCents(budget.Limit)
	if err != nil {
		return &ValidationError{err: err}
	}
	budget.Limit = float64(cents) / 100
	return s.writes.WriteCategory(ctx, budget.Category, func(budgets domain.BudgetRepository, _ domain.ExpenseRepository) error {
		return budgets.UpsertBudget(ctx, budget)
	})
}

func (s *ledger) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	return s.budgets.ListBudgets(ctx)
}

func (s *ledger) AddTransaction(ctx context.Context, transaction domain.Transaction) (domain.Transaction, error) {
	if err := transaction.Validate(); err != nil {
		return domain.Transaction{}, &ValidationError{err: err}
	}
	if transaction.Date.IsZero() || transaction.Date.Year() < 1 || transaction.Date.Year() > 9999 {
		return domain.Transaction{}, &ValidationError{err: errors.New("date is required and must be between years 0001 and 9999")}
	}
	cents, err := domain.AmountCents(transaction.Amount)
	if err != nil {
		return domain.Transaction{}, &ValidationError{err: err}
	}
	transaction.Amount = float64(cents) / 100
	year, month, day := transaction.Date.Date()
	transaction.Date = time.Date(year, month, day, 0, 0, 0, 0, time.UTC)

	var created domain.Transaction
	err = s.writes.WriteCategory(ctx, transaction.Category, func(budgets domain.BudgetRepository, expenses domain.ExpenseRepository) error {
		if transaction.RequestID != "" {
			previous, err := expenses.TransactionByRequestID(ctx, transaction.RequestID)
			switch {
			case err == nil:
				transaction.ID = previous.ID
				if transaction != previous {
					return ErrRequestIDConflict
				}
				created = previous
				return nil
			case !errors.Is(err, domain.ErrTransactionNotFound):
				return err
			}
		}
		if err := checkBudget(ctx, budgets, expenses, transaction.Category, cents); err != nil {
			return err
		}
		var err error
		created, err = expenses.InsertTransaction(ctx, transaction)
		return err
	})
	if err != nil {
		return domain.Transaction{}, err
	}
	return created, nil
}

func (s *ledger) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.expenses.ListTransactions(ctx)
}

func checkBudget(ctx context.Context, budgets domain.BudgetRepository, expenses domain.ExpenseRepository, category string, amountCents int64) error {
	budget, err := budgets.BudgetByCategory(ctx, category)
	if errors.Is(err, domain.ErrBudgetNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	total, err := expenses.SumByCategory(ctx, category)
	if err != nil {
		return err
	}

	remaining := math.Round(budget.Limit*100) - float64(amountCents)
	if !math.IsNaN(budget.Limit) && (math.IsNaN(total) || math.Round(total*100) > remaining) {
		return ErrBudgetExceeded
	}
	return nil
}
