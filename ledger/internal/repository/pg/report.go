package pg

import (
	"context"
	"fmt"
	"time"

	"ledger/internal/domain"
)

func (q queries) ListExpenseCategories(ctx context.Context, from, to time.Time) ([]string, error) {
	const query = `
		SELECT DISTINCT category
		FROM expenses
		WHERE user_id = $1::uuid AND date BETWEEN $2::text::date AND $3::text::date
		ORDER BY category`
	rows, err := q.conn.QueryContext(ctx, query, domain.Owner(ctx), from.Format(time.DateOnly), to.Format(time.DateOnly))
	if err != nil {
		return nil, fmt.Errorf("list report categories: %w", err)
	}
	defer rows.Close()

	var categories []string
	for rows.Next() {
		var category string
		if err := rows.Scan(&category); err != nil {
			return nil, fmt.Errorf("scan report category: %w", err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read report categories: %w", err)
	}
	return categories, nil
}

func (q queries) SumExpensesForPeriod(ctx context.Context, category string, from, to time.Time) (float64, error) {
	const query = `
		SELECT COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE user_id = $1::uuid AND category = $2 AND date BETWEEN $3::text::date AND $4::text::date`
	var total float64
	err := q.conn.QueryRowContext(ctx, query, domain.Owner(ctx), category, from.Format(time.DateOnly), to.Format(time.DateOnly)).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("sum category expenses for report: %w", err)
	}
	return total, nil
}
