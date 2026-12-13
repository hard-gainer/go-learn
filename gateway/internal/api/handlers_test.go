package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ledgerv1 "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type stubConn struct {
	grpc.ClientConnInterface
	invoke func(context.Context, string, any, any) error
}

func (c stubConn) Invoke(ctx context.Context, method string, request, response any, _ ...grpc.CallOption) error {
	return c.invoke(ctx, method, request, response)
}

func routeWithRPC(t *testing.T, wantMethod string, wantRequest, reply proto.Message, rpcErr error) http.Handler {
	t.Helper()
	client := ledgerv1.NewLedgerServiceClient(stubConn{invoke: func(_ context.Context, method string, request, response any) error {
		if method != wantMethod || !proto.Equal(request.(proto.Message), wantRequest) {
			t.Fatalf("RPC = %s %v, want %s %v", method, request, wantMethod, wantRequest)
		}
		if reply != nil {
			proto.Merge(response.(proto.Message), reply)
		}
		return rpcErr
	}})
	mux := http.NewServeMux()
	RegisterRoutes(mux, client)
	return mux
}

func checkHTTP(t *testing.T, handler http.Handler, method, path, body string, wantStatus int, wantBody string) {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	if response.Code != wantStatus || response.Header().Get("Content-Type") != jsonContentType ||
		strings.TrimSpace(response.Body.String()) != wantBody {
		t.Fatalf("%s %s = %d %s, headers = %v; want %d %s", method, path, response.Code, response.Body, response.Header(), wantStatus, wantBody)
	}
}

func TestHTTPRoutesUseLedgerRPC(t *testing.T) {
	const budgetJSON = `{"category":"food","limit":100}`
	const inputJSON = `{"amount":25,"category":"food","description":"lunch","date":"2025-09-10T23:30:00-02:00"}`
	const transactionJSON = `{"id":1,"amount":25,"category":"food","description":"lunch","date":"2025-09-10T00:00:00Z"}`
	budget := &ledgerv1.Budget{Category: "food", Limit: 100}
	transaction := &ledgerv1.Transaction{
		Id: 1, Amount: 25, Category: "food", Description: "lunch",
		Date: timestamppb.New(time.Date(2025, 9, 10, 0, 0, 0, 0, time.UTC)),
	}

	for _, test := range []struct {
		name, method, path, body, rpc string
		request, reply                proto.Message
		code                          int
		response                      string
	}{
		{"set budget", http.MethodPost, "/api/budgets", budgetJSON, ledgerv1.LedgerService_SetBudget_FullMethodName,
			&ledgerv1.CreateBudgetRequest{Category: "food", Limit: 100}, budget, http.StatusCreated, budgetJSON},
		{"list budgets", http.MethodGet, "/api/budgets", "", ledgerv1.LedgerService_ListBudgets_FullMethodName,
			&emptypb.Empty{}, &ledgerv1.ListBudgetsResponse{Budgets: []*ledgerv1.Budget{budget}}, http.StatusOK, "[" + budgetJSON + "]"},
		{"empty budgets", http.MethodGet, "/api/budgets", "", ledgerv1.LedgerService_ListBudgets_FullMethodName,
			&emptypb.Empty{}, &ledgerv1.ListBudgetsResponse{}, http.StatusOK, "[]"},
		{"add transaction", http.MethodPost, "/api/transactions", inputJSON, ledgerv1.LedgerService_AddTransaction_FullMethodName,
			&ledgerv1.CreateTransactionRequest{Category: "food", Amount: 25, Description: "lunch", Date: "2025-09-10"}, transaction, http.StatusCreated, transactionJSON},
		{"list transactions", http.MethodGet, "/api/transactions", "", ledgerv1.LedgerService_ListTransactions_FullMethodName,
			&emptypb.Empty{}, &ledgerv1.ListTransactionsResponse{Transactions: []*ledgerv1.Transaction{transaction}}, http.StatusOK, "[" + transactionJSON + "]"},
		{"empty transactions", http.MethodGet, "/api/transactions", "", ledgerv1.LedgerService_ListTransactions_FullMethodName,
			&emptypb.Empty{}, &ledgerv1.ListTransactionsResponse{}, http.StatusOK, "[]"},
		{"report totals", http.MethodGet, "/api/reports/summary?from=2025-09-01&to=2025-09-30", "", ledgerv1.LedgerService_GetReportSummary_FullMethodName,
			&ledgerv1.ReportSummaryRequest{From: "2025-09-01", To: "2025-09-30"}, &ledgerv1.ReportSummaryResponse{TotalExpenses: 25, Categories: []*ledgerv1.CategorySummary{{Category: "food", Spent: 25}}}, http.StatusOK, `{"categories":[{"category":"food","spent":25,"budget":null,"budget_used_percent":null}],"from":"2025-09-01","to":"2025-09-30","total_expenses":25}`},
		{"empty report", http.MethodGet, "/api/reports/summary?from=2025-09-01&to=2025-09-30", "", ledgerv1.LedgerService_GetReportSummary_FullMethodName,
			&ledgerv1.ReportSummaryRequest{From: "2025-09-01", To: "2025-09-30"}, &ledgerv1.ReportSummaryResponse{}, http.StatusOK, `{"categories":[],"from":"2025-09-01","to":"2025-09-30","total_expenses":0}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := routeWithRPC(t, test.rpc, test.request, test.reply, nil)
			checkHTTP(t, handler, test.method, test.path, test.body, test.code, test.response)
		})
	}
}

func TestLedgerStatusesMapToHTTP(t *testing.T) {
	for _, test := range []struct {
		rpcCode codes.Code
		message string
		code    int
		body    string
	}{
		{codes.InvalidArgument, "amount must be a positive number", http.StatusBadRequest, `{"error":"amount must be a positive number"}`},
		{codes.FailedPrecondition, "budget exceeded", http.StatusConflict, `{"error":"budget exceeded"}`},
		{codes.Aborted, "budget exceeded", http.StatusConflict, `{"error":"budget exceeded"}`},
		{codes.DeadlineExceeded, "deadline exceeded", http.StatusGatewayTimeout, `{"error":"request timed out or was canceled"}`},
		{codes.Internal, "database unavailable", http.StatusInternalServerError, `{"error":"internal server error"}`},
		{codes.Unavailable, "connection lost", http.StatusServiceUnavailable, `{"error":"service unavailable"}`},
	} {
		t.Run(test.rpcCode.String(), func(t *testing.T) {
			handler := routeWithRPC(t, ledgerv1.LedgerService_AddTransaction_FullMethodName,
				&ledgerv1.CreateTransactionRequest{}, nil, status.Error(test.rpcCode, test.message))
			checkHTTP(t, handler, http.MethodPost, "/api/transactions", "{}", test.code, test.body)
		})
	}
}

func TestBulkTransactionsKeepsSourceIndexes(t *testing.T) {
	transaction := func(amount float64, description string) *ledgerv1.CreateTransactionRequest {
		return &ledgerv1.CreateTransactionRequest{Amount: amount, Category: "food", Description: description, Date: "2025-09-10"}
	}
	const body = `[
		{"amount":1,"category":"food","description":"wrong date","date":"2025-02-30"},
		{"amount":25,"category":"food","description":"lunch","date":"2025-09-10"},
		null,
		{"amount":100,"category":"food","description":"dinner","date":"2025-09-10"}
	]`
	handler := routeWithRPC(t, ledgerv1.LedgerService_ImportTransactions_FullMethodName,
		&ledgerv1.ImportTransactionsRequest{Transactions: []*ledgerv1.CreateTransactionRequest{transaction(25, "lunch"), transaction(100, "dinner")}, WorkerCount: 2},
		&ledgerv1.ImportTransactionsResponse{Accepted: 1, Rejected: 1, Errors: []*ledgerv1.ImportFailure{{Index: 1, Error: "budget exceeded"}}}, nil)
	checkHTTP(t, handler, http.MethodPost, "/api/transactions/bulk?workers=2", body, http.StatusOK,
		`{"accepted":1,"rejected":3,"errors":[{"index":0,"error":"invalid JSON: date must be YYYY-MM-DD or RFC 3339"},{"index":2,"error":"transaction must be a JSON object"},{"index":3,"error":"budget exceeded"}]}`)

	handler = routeWithRPC(t, ledgerv1.LedgerService_ImportTransactions_FullMethodName,
		&ledgerv1.ImportTransactionsRequest{WorkerCount: defaultImportWorkers}, &ledgerv1.ImportTransactionsResponse{}, nil)
	checkHTTP(t, handler, http.MethodPost, "/api/transactions/bulk", "[]", http.StatusOK, `{"accepted":0,"rejected":0,"errors":[]}`)
}

func TestInvalidHTTPRequestsDoNotCallLedger(t *testing.T) {
	for _, test := range []struct{ path, body, errorPrefix string }{
		{"/api/budgets", `{"limit":}`, "invalid JSON:"},
		{"/api/transactions", `{"amount":}`, "invalid JSON:"},
		{"/api/transactions", "{} {}", "request body must contain exactly one JSON object"},
		{"/api/transactions", `{"date":"2025-02-30"}`, "invalid JSON: date must be YYYY-MM-DD or RFC 3339"},
		{"/api/transactions/bulk", "{}", "invalid JSON:"},
		{"/api/transactions/bulk", "null", "request body must be an array of transactions"},
		{"/api/transactions/bulk", "[{]", "invalid JSON:"},
		{"/api/transactions/bulk", "[] []", "request body must contain exactly one JSON array"},
		{"/api/transactions/bulk?workers=0", "[]", "workers must be an integer from 1 to 32"},
		{"/api/transactions/bulk?workers=33", "[]", "workers must be an integer from 1 to 32"},
		{"/api/transactions/bulk?workers=", "[]", "workers must be an integer from 1 to 32"},
	} {
		handler := routeWithRPC(t, "", nil, nil, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body)))
		if response.Code != http.StatusBadRequest || response.Header().Get("Content-Type") != jsonContentType ||
			!strings.HasPrefix(response.Body.String(), `{"error":"`+test.errorPrefix) {
			t.Errorf("%s %s = %d %s", test.path, test.body, response.Code, response.Body)
		}
	}
}
