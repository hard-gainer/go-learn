package core

import (
	"context"
	"time"

	"ledger/internal/domain"
	"ledger/internal/repository/pg"
)

type CategoryTotal = domain.CategoryTotal

func (s *Storage) SummarizeExpenses(ctx context.Context, from, to time.Time) ([]CategoryTotal, error) {
	return pg.New(s.conn).SummarizeExpenses(ctx, from, to)
}
