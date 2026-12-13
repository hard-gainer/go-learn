package pg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"ledger/internal/domain"
)

func (q queries) InsertTransaction(ctx context.Context, transaction domain.Transaction) (domain.Transaction, error) {
	const query = `
		INSERT INTO expenses (user_id, amount, category, description, date, request_id)
		VALUES ($1::uuid, $2::text::numeric(14,2), $3, $4, $5::text::date, NULLIF($6, ''))
		RETURNING id, amount, date`
	amount := strconv.FormatFloat(transaction.Amount, 'f', -1, 64)
	err := q.conn.QueryRowContext(ctx, query, domain.Owner(ctx), amount, transaction.Category, transaction.Description, transaction.Date.Format(time.DateOnly), transaction.RequestID).
		Scan(&transaction.ID, &transaction.Amount, &transaction.Date)
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("insert transaction: %w", err)
	}
	return transaction, nil
}

func (q queries) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	const query = `
		SELECT id, amount, category, COALESCE(description, ''), date, COALESCE(request_id, '')
		FROM expenses WHERE user_id = $1::uuid ORDER BY date DESC, id DESC`
	rows, err := q.conn.QueryContext(ctx, query, domain.Owner(ctx))
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	transactions := make([]domain.Transaction, 0)
	for rows.Next() {
		var transaction domain.Transaction
		if err := rows.Scan(&transaction.ID, &transaction.Amount, &transaction.Category, &transaction.Description, &transaction.Date, &transaction.RequestID); err != nil {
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
	err := q.conn.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE user_id = $1::uuid AND category = $2`, domain.Owner(ctx), category).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("sum expenses by category: %w", err)
	}
	return total, nil
}

func (q queries) TransactionByRequestID(ctx context.Context, requestID string) (domain.Transaction, error) {
	const query = `
		SELECT id, amount, category, COALESCE(description, ''), date
		FROM expenses WHERE user_id = $1::uuid AND request_id = $2`
	transaction := domain.Transaction{RequestID: requestID}
	err := q.conn.QueryRowContext(ctx, query, domain.Owner(ctx), requestID).
		Scan(&transaction.ID, &transaction.Amount, &transaction.Category, &transaction.Description, &transaction.Date)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Transaction{}, domain.ErrTransactionNotFound
	}
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("get transaction by request ID: %w", err)
	}
	return transaction, nil
}
