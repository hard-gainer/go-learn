package pg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"ledger/internal/domain"
)

func (q queries) UpsertBudget(ctx context.Context, budget domain.Budget) error {
	const query = `INSERT INTO budgets (category, limit_amount) VALUES ($1, $2::text::numeric(14,2))
		ON CONFLICT (category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount`
	if _, err := q.conn.ExecContext(ctx, query, budget.Category, strconv.FormatFloat(budget.Limit, 'f', -1, 64)); err != nil {
		return fmt.Errorf("set budget: %w", err)
	}
	return nil
}

func (q queries) BudgetByCategory(ctx context.Context, category string) (domain.Budget, error) {
	var budget domain.Budget
	err := q.conn.QueryRowContext(ctx, `SELECT category, limit_amount FROM budgets WHERE category = $1`, category).
		Scan(&budget.Category, &budget.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, domain.ErrBudgetNotFound
	}
	if err != nil {
		return domain.Budget{}, fmt.Errorf("get budget by category: %w", err)
	}
	return budget, nil
}

func (q queries) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	rows, err := q.conn.QueryContext(ctx, `SELECT category, limit_amount FROM budgets ORDER BY category`)
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	defer rows.Close()

	budgets := make([]domain.Budget, 0)
	for rows.Next() {
		var budget domain.Budget
		if err := rows.Scan(&budget.Category, &budget.Limit); err != nil {
			return nil, fmt.Errorf("scan budget: %w", err)
		}
		budgets = append(budgets, budget)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read budgets: %w", err)
	}
	return budgets, nil
}
