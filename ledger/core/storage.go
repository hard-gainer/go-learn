package core

import (
	"context"
	"database/sql"

	"ledger/internal/db"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
)

var ErrBudgetExceeded = service.ErrBudgetExceeded

type Storage struct {
	conn *sql.DB
	svc  service.Service
}

func NewStorage(conn *sql.DB) *Storage {
	repository := pg.New(conn)
	return &Storage{conn: conn, svc: service.New(repository, repository, repository)}
}

func OpenStorage() (*Storage, error) {
	conn, err := db.Open(context.Background())
	if err != nil {
		return nil, err
	}
	return NewStorage(conn), nil
}

func (s *Storage) Close() error {
	return s.conn.Close()
}

func (s *Storage) SetBudget(budget Budget) error {
	return s.svc.SetBudget(context.Background(), budget)
}

func (s *Storage) ListBudgets() ([]Budget, error) {
	return s.svc.ListBudgets(context.Background())
}

func (s *Storage) AddTransaction(transaction Transaction) (Transaction, error) {
	return s.svc.AddTransaction(context.Background(), transaction)
}

func (s *Storage) ListTransactions() ([]Transaction, error) {
	return s.svc.ListTransactions(context.Background())
}
