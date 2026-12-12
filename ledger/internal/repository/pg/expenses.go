package pg

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"ledger/internal/domain"
)

func (q queries) InsertTransaction(ctx context.Context, transaction domain.Transaction) (domain.Transaction, error) {
	const query = `
		INSERT INTO expenses (amount, category, description, date)
		VALUES ($1::text::numeric(14,2), $2, $3, $4::text::date)
		RETURNING id, amount, date`
	amount := strconv.FormatFloat(transaction.Amount, 'f', -1, 64)
	err := q.conn.QueryRowContext(ctx, query, amount, transaction.Category, transaction.Description, transaction.Date.Format(time.DateOnly)).
		Scan(&transaction.ID, &transaction.Amount, &transaction.Date)
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("insert transaction: %w", err)
	}
	return transaction, nil
}

func (q queries) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	const query = `
		SELECT id, amount, category, COALESCE(description, ''), date
		FROM expenses ORDER BY date DESC, id DESC`
	rows, err := q.conn.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	transactions := make([]domain.Transaction, 0)
	for rows.Next() {
		var transaction domain.Transaction
		if err := rows.Scan(&transaction.ID, &transaction.Amount, &transaction.Category, &transaction.Description, &transaction.Date); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		transactions = append(transactions, transaction)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read transactions: %w", err)
	}
	return transactions, nil
}

func (q queries) SumByCategory(ctx context.Context, category string) (float64, error) {
	var total float64
	err := q.conn.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1`, category).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("sum expenses by category: %w", err)
	}
	return total, nil
}
