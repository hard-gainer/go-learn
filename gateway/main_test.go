package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ledgerv1 "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type unusedClient struct{ ledgerv1.LedgerServiceClient }

func TestServerJSONResponses(t *testing.T) {
	handler := newHandler(unusedClient{}, 2*time.Second)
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

type blockingBudgetClient struct {
	ledgerv1.LedgerServiceClient
	stopped chan error
}

func (c blockingBudgetClient) ListBudgets(ctx context.Context, _ *emptypb.Empty, _ ...grpc.CallOption) (*ledgerv1.ListBudgetsResponse, error) {
	<-ctx.Done()
	c.stopped <- ctx.Err()
	return nil, ctx.Err()
}

func TestAPIRequestTimeout(t *testing.T) {
	stopped := make(chan error, 1)
	handler := newHandler(blockingBudgetClient{stopped: stopped}, 20*time.Millisecond)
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
