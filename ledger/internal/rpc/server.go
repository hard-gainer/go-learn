package rpc

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"ledger/app"
	"ledger/internal/domain"
	"ledger/internal/report"
	ledgerv1 "ledger/ledger/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Server struct {
	ledgerv1.UnimplementedLedgerServiceServer
	service app.Service
	reports *report.DetailedService
}

func New(service app.Service, reports *report.DetailedService) *Server {
	return &Server{service: service, reports: reports}
}

func (s *Server) AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	tx, err := transactionFromRequest(req)
	if err != nil {
		return nil, err
	}
	created, err := s.service.AddTransaction(ctx, tx)
	if err != nil {
		return nil, serviceError(ctx, "add transaction", err)
	}
	return transactionResponse(created), nil
}

func (s *Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListTransactionsResponse, error) {
	transactions, err := s.service.ListTransactions(ctx)
	if err != nil {
		return nil, serviceError(ctx, "list transactions", err)
	}
	response := &ledgerv1.ListTransactionsResponse{Transactions: make([]*ledgerv1.Transaction, 0, len(transactions))}
	for _, tx := range transactions {
		response.Transactions = append(response.Transactions, transactionResponse(tx))
	}
	return response, nil
}

func (s *Server) SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	budget := app.Budget{Category: req.GetCategory(), Limit: req.GetLimit()}
	if err := s.service.SetBudget(ctx, budget); err != nil {
		return nil, serviceError(ctx, "set budget", err)
	}
	cents, err := domain.AmountCents(budget.Limit)
	if err != nil {
		return nil, serviceError(ctx, "normalize budget", err)
	}
	return &ledgerv1.Budget{Category: budget.Category, Limit: float64(cents) / 100}, nil
}

func (s *Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListBudgetsResponse, error) {
	budgets, err := s.service.ListBudgets(ctx)
	if err != nil {
		return nil, serviceError(ctx, "list budgets", err)
	}
	response := &ledgerv1.ListBudgetsResponse{Budgets: make([]*ledgerv1.Budget, 0, len(budgets))}
	for _, budget := range budgets {
		response.Budgets = append(response.Budgets, &ledgerv1.Budget{Category: budget.Category, Limit: budget.Limit})
	}
	return response, nil
}

func (s *Server) GetReportSummary(ctx context.Context, req *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
	from, fromErr := time.Parse(time.DateOnly, req.GetFrom())
	to, toErr := time.Parse(time.DateOnly, req.GetTo())
	if fromErr != nil || toErr != nil || len(req.GetFrom()) != len(time.DateOnly) || len(req.GetTo()) != len(time.DateOnly) {
		return nil, status.Error(codes.InvalidArgument, "from and to must be YYYY-MM-DD")
	}
	summary, cacheStatus, err := s.reports.Summary(ctx, from, to)
	if err != nil {
		return nil, serviceError(ctx, "get report summary", err)
	}
	result := &ledgerv1.ReportSummaryResponse{
		Totals: make(map[string]float64, len(summary.Categories)), TotalExpenses: summary.Total, CacheStatus: cacheStatus,
	}
	for _, row := range summary.Categories {
		result.Totals[row.Category] = row.Spent
		result.Categories = append(result.Categories, &ledgerv1.CategorySummary{
			Category: row.Category, Spent: row.Spent, Budget: row.Budget, BudgetUsedPercent: row.BudgetUsedPercent,
		})
	}
	return result, nil
}

func (s *Server) ImportTransactions(ctx context.Context, req *ledgerv1.ImportTransactionsRequest) (*ledgerv1.ImportTransactionsResponse, error) {
	items := req.GetTransactions()
	transactions := make([]app.Transaction, 0, len(items))
	indexes := make([]int, 0, len(items))
	response := &ledgerv1.ImportTransactionsResponse{}
	for index, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, status.FromContextError(err).Err()
		}
		tx, err := transactionFromRequest(item)
		if err != nil {
			response.Errors = append(response.Errors, &ledgerv1.ImportFailure{Index: int64(index), Error: status.Convert(err).Message()})
			continue
		}
		transactions = append(transactions, tx)
		indexes = append(indexes, index)
	}
	summary, err := s.service.ImportTransactions(ctx, transactions, int(req.GetWorkerCount()))
	if err != nil {
		return nil, serviceError(ctx, "import transactions", err)
	}
	response.Accepted = summary.Accepted
	response.Rejected = summary.Rejected + int64(len(response.Errors))
	for _, failure := range summary.Errors {
		index := indexes[failure.Index]
		err := serviceError(ctx, fmt.Sprintf("import transaction at index %d", index), failure.Err)
		response.Errors = append(response.Errors, &ledgerv1.ImportFailure{Index: int64(index), Error: status.Convert(err).Message()})
	}
	slices.SortFunc(response.Errors, func(a, b *ledgerv1.ImportFailure) int { return cmp.Compare(a.Index, b.Index) })
	return response, nil
}

func (s *Server) ImportCSV(ctx context.Context, req *ledgerv1.ImportCSVRequest) (*ledgerv1.ImportTransactionsResponse, error) {
	summary, err := s.service.ImportCSV(ctx, req.GetData())
	if err != nil {
		return nil, serviceError(ctx, "import CSV", err)
	}
	result := &ledgerv1.ImportTransactionsResponse{Accepted: summary.Accepted, Rejected: summary.Rejected}
	for _, failure := range summary.Errors {
		err := serviceError(ctx, fmt.Sprintf("import CSV line %d", failure.Index), failure.Err)
		result.Errors = append(result.Errors, &ledgerv1.ImportFailure{
			Index: int64(failure.Index), Error: status.Convert(err).Message(),
		})
	}
	return result, nil
}

func (s *Server) ExportCSV(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.CSVExport, error) {
	raw, err := s.service.ExportCSV(ctx)
	if err != nil {
		return nil, serviceError(ctx, "export CSV", err)
	}
	return &ledgerv1.CSVExport{Data: raw}, nil
}

func transactionFromRequest(req *ledgerv1.CreateTransactionRequest) (app.Transaction, error) {
	date, err := domain.ParseTransactionDate(req.GetDate())
	if err != nil {
		return app.Transaction{}, status.Error(codes.InvalidArgument, err.Error())
	}
	return app.Transaction{
		Amount: req.GetAmount(), Category: req.GetCategory(), Description: req.GetDescription(),
		Date: date, RequestID: req.GetRequestId(),
	}, nil
}

func transactionResponse(tx app.Transaction) *ledgerv1.Transaction {
	return &ledgerv1.Transaction{
		Id: int64(tx.ID), Amount: tx.Amount, Category: tx.Category,
		Description: tx.Description, Date: timestamppb.New(tx.Date),
	}
}

func serviceError(ctx context.Context, operation string, err error) error {
	var invalid *app.ValidationError
	switch {
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err()
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	case errors.As(err, &invalid):
		return status.Error(codes.InvalidArgument, invalid.Error())
	case errors.Is(err, domain.ErrInvalidReportRange):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, app.ErrRequestIDConflict):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, app.ErrBudgetExceeded):
		return status.Error(codes.FailedPrecondition, app.ErrBudgetExceeded.Error())
	default:
		log.Printf("%s: %v", operation, err)
		return status.Error(codes.Internal, "internal server error")
	}
}
