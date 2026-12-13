package pg

import (
	"context"
	"database/sql"
	"fmt"

	"ledger/internal/domain"
)

type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type queries struct {
	conn queryer
}

type Repository struct {
	queries
	pool *sql.DB
}

func New(pool *sql.DB) *Repository {
	return &Repository{queries: queries{conn: pool}, pool: pool}
}

func (r *Repository) WriteCategory(ctx context.Context, _ string, write func(domain.BudgetRepository, domain.ExpenseRepository) error) error {
	tx, err := r.pool.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, domain.Owner(ctx)); err != nil {
		return fmt.Errorf("lock ledger owner: %w", err)
	}
	repo := queries{conn: tx}
	if err := write(repo, repo); err != nil {
		return err
	}
	const bump = `INSERT INTO report_revisions (user_id, revision) VALUES ($1::uuid, 1)
		ON CONFLICT (user_id) DO UPDATE SET revision = report_revisions.revision + 1`
	if _, err := tx.ExecContext(ctx, bump, domain.Owner(ctx)); err != nil {
		return fmt.Errorf("update report revision: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit ledger write: %w", err)
	}
	return nil
}
