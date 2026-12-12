package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ledger "ledger/app"
)

func TestReportSummary(t *testing.T) {
	svc := newTestService(t)
	for _, entry := range []struct {
		category string
		amount   float64
		date     string
	}{
		{"food", 12.25, "2025-09-01"},
		{"food", 2.50, "2025-09-30"},
		{"travel", 8, "2025-09-30"},
		{"outside", 50, "2025-10-01"},
	} {
		date, err := time.Parse(time.DateOnly, entry.date)
		if err != nil {
			t.Fatal(err)
		}
		_, err = svc.AddTransaction(t.Context(), ledger.Transaction{
			Category: entry.category, Amount: entry.amount, Date: date, Description: "test expense",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, svc)
	for _, tc := range []struct {
		query string
		code  int
		body  string
	}{
		{"?from=2025-09-01&to=2025-09-30", http.StatusOK, `{"food":14.75,"travel":8}`},
		{"?from=2025-10-02&to=2025-10-02", http.StatusOK, `{}`},
		{"?from=2025-09-01", http.StatusBadRequest, `{"error":"from and to must be YYYY-MM-DD"}`},
		{"?from=2025-09-31&to=2025-09-30", http.StatusBadRequest, `{"error":"from and to must be YYYY-MM-DD"}`},
		{"?from=2025-09-30&to=2025-09-01", http.StatusBadRequest, `{"error":"report start date must not be after end date"}`},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/reports/summary"+tc.query, nil))
		if w.Code != tc.code || w.Header().Get("Content-Type") != jsonContentType || strings.TrimSpace(w.Body.String()) != tc.body {
			t.Errorf("%s: status = %d, headers = %v, body = %s", tc.query, w.Code, w.Header(), w.Body)
		}
	}
}

func TestReportSummaryCanceled(t *testing.T) {
	handler := reportSummary(func(context.Context, time.Time, time.Time) ([]ledger.CategoryTotal, error) {
		return nil, context.Canceled
	})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/reports/summary?from=2025-09-01&to=2025-09-30", nil))
	if w.Code != http.StatusGatewayTimeout || w.Header().Get("Content-Type") != jsonContentType ||
		strings.TrimSpace(w.Body.String()) != `{"error":"request timed out or was canceled"}` {
		t.Fatalf("status = %d, headers = %v, body = %s", w.Code, w.Header(), w.Body)
	}
}
