package domain

import (
	"context"
	"errors"
)

var ErrBudgetNotFound = errors.New("budget not found")

type BudgetRepository interface {
	UpsertBudget(ctx context.Context, budget Budget) error
	BudgetByCategory(ctx context.Context, category string) (Budget, error)
	ListBudgets(ctx context.Context) ([]Budget, error)
}

type ExpenseRepository interface {
	InsertTransaction(ctx context.Context, transaction Transaction) (Transaction, error)
	ListTransactions(ctx context.Context) ([]Transaction, error)
	SumByCategory(ctx context.Context, category string) (float64, error)
}

type CategoryWriter interface {
	WriteCategory(ctx context.Context, category string, write func(BudgetRepository, ExpenseRepository) error) error
}
