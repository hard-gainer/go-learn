package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ledger "ledger/app"
)

type unusedService struct{ ledger.Service }

func TestServerJSONResponses(t *testing.T) {
	handler := newHandler(unusedService{}, 2*time.Second)
	for _, tc := range []struct {
		method string
		path   string
		status int
		body   string
	}{
		{http.MethodGet, "/ping", http.StatusOK, `"pong"`},
		{http.MethodGet, "/missing", http.StatusNotFound, `{"error":"Not Found"}`},
		{http.MethodPost, "/ping", http.StatusMethodNotAllowed, `{"error":"Method Not Allowed"}`},
		{http.MethodPut, "/api/budgets/food", http.StatusNotImplemented, `{"error":"Not Implemented"}`},
		{http.MethodGet, "//ping", http.StatusTemporaryRedirect, `{"location":"/ping"}`},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || w.Header().Get("Content-Type") != "application/json; charset=utf-8" || strings.TrimSpace(w.Body.String()) != tc.body {
				t.Fatalf("status = %d, headers = %v, body = %s", w.Code, w.Header(), w.Body)
			}
			if tc.status == http.StatusMethodNotAllowed && w.Header().Get("Allow") != "GET, HEAD" {
				t.Fatalf("Allow = %q", w.Header().Get("Allow"))
			}
			if tc.status == http.StatusTemporaryRedirect && w.Header().Get("Location") != "/ping" {
				t.Fatalf("Location = %q", w.Header().Get("Location"))
			}
		})
	}
}

type blockingBudgetService struct {
	ledger.Service
	stopped chan error
}

func (s blockingBudgetService) ListBudgets(ctx context.Context) ([]ledger.Budget, error) {
	<-ctx.Done()
	s.stopped <- ctx.Err()
	return nil, ctx.Err()
}

func TestAPIRequestTimeout(t *testing.T) {
	stopped := make(chan error, 1)
	handler := newHandler(blockingBudgetService{stopped: stopped}, 20*time.Millisecond)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/budgets", nil))
	if w.Code != http.StatusGatewayTimeout || w.Header().Get("Content-Type") != "application/json; charset=utf-8" ||
		strings.TrimSpace(w.Body.String()) != `{"error":"request timed out or was canceled"}` {
		t.Fatalf("status = %d, headers = %v, body = %s", w.Code, w.Header(), w.Body)
	}
	select {
	case err := <-stopped:
		if err != context.DeadlineExceeded {
			t.Fatalf("handler context error = %v, want deadline exceeded", err)
		}
	case <-time.After(time.Second):
		t.Fatal("handler did not observe cancellation")
	}
}
