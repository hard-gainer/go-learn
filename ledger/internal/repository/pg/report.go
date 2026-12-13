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

func (q queries) ReportRevision(ctx context.Context) (int64, error) {
	var revision int64
	const query = `SELECT COALESCE((SELECT revision FROM report_revisions WHERE user_id = $1::uuid), 0)`
	err := q.conn.QueryRowContext(ctx, query, domain.Owner(ctx)).Scan(&revision)
	return revision, err
}

func (q queries) ReadReport(ctx context.Context, from, to time.Time) (domain.Report, error) {
	const query = `
		WITH spending AS (
			SELECT category, SUM(amount) AS spent FROM expenses
			WHERE user_id = $1::uuid AND date BETWEEN $2::text::date AND $3::text::date
			GROUP BY category
		), limits AS (
			SELECT category, limit_amount FROM budgets WHERE user_id = $1::uuid
		)
		SELECT category, COALESCE(spent, 0), limit_amount,
		       CASE WHEN limit_amount IS NOT NULL THEN ROUND(COALESCE(spent, 0) * 100 / limit_amount, 2) END,
		       SUM(COALESCE(spent, 0)) OVER ()
		FROM spending FULL JOIN limits USING (category)
		ORDER BY category`
	rows, err := q.conn.QueryContext(ctx, query, domain.Owner(ctx), from.Format(time.DateOnly), to.Format(time.DateOnly))
	if err != nil {
		return domain.Report{}, fmt.Errorf("query report: %w", err)
	}
	defer rows.Close()
	result := domain.Report{Categories: make([]domain.CategorySummary, 0)}
	for rows.Next() {
		var row domain.CategorySummary
		if err := rows.Scan(&row.Category, &row.Spent, &row.Budget, &row.BudgetUsedPercent, &result.Total); err != nil {
			return domain.Report{}, fmt.Errorf("scan report: %w", err)
		}
		result.Categories = append(result.Categories, row)
	}
	return result, rows.Err()
}
