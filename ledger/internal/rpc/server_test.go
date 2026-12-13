package rpc

import (
	"context"
	"errors"
	"maps"
	"net"
	"testing"
	"time"

	"ledger/app"
	"ledger/internal/report"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
	ledgerv1 "ledger/ledger/v1"
	"ledger/testutil"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

func testClient(t *testing.T, service app.Service, reports *report.DetailedService) ledgerv1.LedgerServiceClient {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(server, New(service, reports))
	go server.Serve(listener)
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///ledger", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return ledgerv1.NewLedgerServiceClient(conn)
}

func TestLedgerRPCWithPostgreSQL(t *testing.T) {
	repository := pg.New(testutil.NewPostgres(t, "../../migrations"))
	client := testClient(t, service.New(repository, repository, repository), report.NewDetailed(repository, nil, time.Second))
	ctx := t.Context()
	empty := &emptypb.Empty{}

	_, err := client.SetBudget(ctx, &ledgerv1.CreateBudgetRequest{Category: "food"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid budget error = %v", err)
	}
	budget, err := client.SetBudget(ctx, &ledgerv1.CreateBudgetRequest{Category: "food", Limit: 50})
	if err != nil || budget.GetCategory() != "food" || budget.GetLimit() != 50 {
		t.Fatalf("SetBudget() = %v, %v", budget, err)
	}
	budgets, err := client.ListBudgets(ctx, empty)
	if err != nil || len(budgets.GetBudgets()) != 1 || budgets.GetBudgets()[0].GetLimit() != 50 {
		t.Fatalf("ListBudgets() = %v, %v", budgets, err)
	}

	transaction := func(category string, amount float64, date string) *ledgerv1.CreateTransactionRequest {
		return &ledgerv1.CreateTransactionRequest{Category: category, Amount: amount, Date: date, Description: "test expense"}
	}
	_, err = client.AddTransaction(ctx, transaction("food", 1, "2025-02-30"))
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid transaction date error = %v", err)
	}
	results := make(chan codes.Code, 2)
	for range 2 {
		go func() {
			_, err := client.AddTransaction(ctx, transaction("food", 30, "2025-09-01T23:30:00-02:00"))
			results <- status.Code(err)
		}()
	}
	counts := make(map[codes.Code]int)
	for range 2 {
		counts[<-results]++
	}
	if counts[codes.OK] != 1 || counts[codes.FailedPrecondition] != 1 {
		t.Fatalf("concurrent transaction statuses = %v", counts)
	}

	txs, err := client.ListTransactions(ctx, empty)
	if err != nil || len(txs.GetTransactions()) != 1 || txs.GetTransactions()[0].GetId() == 0 ||
		txs.GetTransactions()[0].GetDate().AsTime().Format(time.DateOnly) != "2025-09-01" {
		t.Fatalf("ListTransactions() = %v, %v", txs, err)
	}

	_, err = client.AddTransaction(ctx, transaction("outside", 99, "2025-10-01"))
	if err != nil {
		t.Fatal(err)
	}
	batch, err := client.ImportTransactions(ctx, &ledgerv1.ImportTransactionsRequest{
		WorkerCount: 3,
		Transactions: []*ledgerv1.CreateTransactionRequest{
			transaction("food", 5, "2025-09-31"),
			transaction("food", 10, "2025-09-30"),
			transaction("food", 30, "2025-09-30"),
			transaction("travel", 5, "2025-09-30"),
			transaction("food", -1, "2025-09-30"),
		},
	})
	if err != nil || batch.GetAccepted() != 2 || batch.GetRejected() != 3 || len(batch.GetErrors()) != 3 {
		t.Fatalf("ImportTransactions() = %v, %v", batch, err)
	}
	expected := map[int64]string{0: "date must be YYYY-MM-DD or RFC 3339", 2: "budget exceeded", 4: "amount must be a positive number"}
	rejected := make(map[int64]string)
	for _, failure := range batch.GetErrors() {
		rejected[failure.GetIndex()] = failure.GetError()
	}
	if !maps.Equal(rejected, expected) {
		t.Fatalf("import errors = %v, want %v", rejected, expected)
	}

	report, err := client.GetReportSummary(ctx, &ledgerv1.ReportSummaryRequest{From: "2025-09-01", To: "2025-09-30"})
	if err != nil || !maps.Equal(report.GetTotals(), map[string]float64{"food": 40, "travel": 5}) {
		t.Fatalf("GetReportSummary() = %v, %v", report, err)
	}
	for _, from := range []string{"", "2025-09-31", "2025-10-01"} {
		_, err := client.GetReportSummary(ctx, &ledgerv1.ReportSummaryRequest{From: from, To: "2025-09-30"})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("invalid range from %q returned %v", from, err)
		}
	}
}

type failingStore struct {
	app.Service
	entered chan struct{}
	stopped chan error
}

func (s failingStore) ListBudgets(ctx context.Context) ([]app.Budget, error) {
	close(s.entered)
	<-ctx.Done()
	s.stopped <- ctx.Err()
	return nil, ctx.Err()
}

func (s failingStore) ListTransactions(context.Context) ([]app.Transaction, error) {
	return nil, errors.New("unexpected database failure")
}

func TestLedgerRPCPreservesDeadlineAndMasksInternalErrors(t *testing.T) {
	store := failingStore{entered: make(chan struct{}), stopped: make(chan error, 1)}
	client := testClient(t, store, nil)
	_, err := client.ListTransactions(t.Context(), &emptypb.Empty{})
	if status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal server error" {
		t.Fatalf("internal error = %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	_, err = client.ListBudgets(ctx, &emptypb.Empty{})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("deadline error = %v", err)
	}
	select {
	case <-store.entered:
		select {
		case err := <-store.stopped:
			if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
				t.Fatalf("service context error = %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("service did not observe the gRPC deadline")
		}
	default:
		t.Fatal("RPC did not reach the service")
	}
}
