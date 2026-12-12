package service

import (
	"context"
	"errors"
	"math"
	"math/big"
	"strconv"
	"time"

	"ledger/internal/domain"
)

var ErrBudgetExceeded = errors.New("budget exceeded")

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
	amountCents, err := transactionCents(transaction.Amount)
	if err != nil {
		return domain.Transaction{}, err
	}

	var created domain.Transaction
	err = s.writes.WriteCategory(ctx, transaction.Category, func(budgets domain.BudgetRepository, expenses domain.ExpenseRepository) error {
		if err := checkBudget(ctx, budgets, expenses, transaction.Category, amountCents); err != nil {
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

func transactionCents(amount float64) (int64, error) {
	decimal, ok := new(big.Rat).SetString(strconv.FormatFloat(amount, 'f', -1, 64))
	if !ok {
		return 0, errors.New("transaction amount must be finite")
	}
	decimal.Mul(decimal, big.NewRat(100, 1))
	cents, err := strconv.ParseInt(decimal.FloatString(0), 10, 64)
	const maxAmountCents = 99_999_999_999_999
	if err != nil || cents > maxAmountCents {
		return 0, errors.New("transaction amount exceeds the supported range")
	}
	return cents, nil
}
