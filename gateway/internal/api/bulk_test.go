package api

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ledger "ledger/app"
)

func TestBulkTransactionsKeepsSourceIndexesAndEnforcesBudget(t *testing.T) {
	svc := newTestService(t)
	setTestBudget(t, svc, ledger.Budget{Category: "food", Limit: 10})
	mux := http.NewServeMux()
	RegisterRoutes(mux, svc)

	const body = `[
		{"category":"food","amount":1,"description":"invalid date","date":"2025-02-30"},
		{"category":"food","amount":6,"description":"lunch","date":"2025-09-10"},
		{"category":"food","amount":-1,"description":"invalid amount","date":"2025-09-10"},
		{"category":"food","amount":6,"description":"dinner","date":"2025-09-10"},
		{"category":"travel","amount":3,"description":"ticket","date":"2025-09-10T10:00:00Z"},
		null,
		{"category":"food","amount":20,"description":"too expensive","date":"2025-09-10"}
	]`
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/transactions/bulk?workers=4", strings.NewReader(body)))
	var got bulkResponse
	err := json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != jsonContentType || err != nil ||
		got.Accepted != 2 || got.Rejected != 5 || len(got.Errors) != 5 {
		t.Fatalf("status = %d, headers = %v, body = %s, decode error = %v", w.Code, w.Header(), w.Body, err)
	}

	failures := make(map[int]string)
	previous := -1
	for _, failure := range got.Errors {
		if failure.Index <= previous {
			t.Fatalf("errors are out of order or duplicated: %+v", got.Errors)
		}
		previous = failure.Index
		failures[failure.Index] = failure.Error
	}
	_, firstFoodRejected := failures[1]
	_, secondFoodRejected := failures[3]
	if firstFoodRejected == secondFoodRejected || failures[0] != "invalid JSON: date must be YYYY-MM-DD or RFC 3339" ||
		failures[2] != "amount must be a positive number" || failures[5] != "transaction must be a JSON object" ||
		failures[6] != "budget exceeded" || (failures[1] != "budget exceeded" && failures[3] != "budget exceeded") {
		t.Fatalf("unexpected errors: %+v", got.Errors)
	}
	stored := storedTransactions(t, svc)
	amounts := make(map[string]float64)
	for _, transaction := range stored {
		amounts[transaction.Category] += transaction.Amount
	}
	if len(stored) != 2 || !maps.Equal(amounts, map[string]float64{"food": 6, "travel": 3}) {
		t.Fatalf("stored transactions = %+v, want one food and one travel transaction within budget", stored)
	}
}

func TestBulkTransactionsValidatesRequest(t *testing.T) {
	for _, tc := range []struct {
		name    string
		query   string
		body    string
		status  int
		workers int
	}{
		{name: "default", body: `[]`, status: http.StatusOK, workers: defaultImportWorkers},
		{name: "explicit workers", query: "?workers=1", body: `[]`, status: http.StatusOK, workers: 1},
		{name: "invalid workers", query: "?workers=33", body: `[]`, status: http.StatusBadRequest},
		{name: "empty workers", query: "?workers=", body: `[]`, status: http.StatusBadRequest},
		{name: "not array", body: `{}`, status: http.StatusBadRequest},
		{name: "null", body: `null`, status: http.StatusBadRequest},
		{name: "invalid JSON", body: `[{]`, status: http.StatusBadRequest},
		{name: "trailing JSON", body: `[] []`, status: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var workers int
			handler := bulkTransactions(func(_ context.Context, transactions []ledger.Transaction, workerCount int) (ledger.ImportSummary, error) {
				workers = workerCount
				if len(transactions) != 0 {
					t.Errorf("passed %d transactions, want zero", len(transactions))
				}
				return ledger.ImportSummary{}, nil
			})
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/transactions/bulk"+tc.query, strings.NewReader(tc.body)))
			if w.Code != tc.status || workers != tc.workers {
				t.Fatalf("status = %d, workers = %d, body = %s", w.Code, workers, w.Body)
			}
			if tc.status == http.StatusOK && strings.TrimSpace(w.Body.String()) != `{"accepted":0,"rejected":0,"errors":[]}` {
				t.Fatalf("empty import response = %s", w.Body)
			}
		})
	}
}

func TestBulkTransactionsCanceled(t *testing.T) {
	handler := bulkTransactions(func(context.Context, []ledger.Transaction, int) (ledger.ImportSummary, error) {
		return ledger.ImportSummary{Accepted: 1}, context.Canceled
	})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/transactions/bulk", strings.NewReader(`[]`)))
	if w.Code != http.StatusGatewayTimeout || w.Header().Get("Content-Type") != jsonContentType ||
		strings.TrimSpace(w.Body.String()) != `{"error":"request timed out or was canceled"}` {
		t.Fatalf("status = %d, headers = %v, body = %s", w.Code, w.Header(), w.Body)
	}
}
