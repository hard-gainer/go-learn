package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gateway/internal/api"
	ledgerv1 "gateway/ledger/v1"

	"github.com/golang-jwt/jwt/v5"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type unusedClient struct{ ledgerv1.LedgerServiceClient }

func TestServerJSONResponses(t *testing.T) {
	handler := newHandler(unusedClient{}, nil, testAuthorization(t), 2*time.Second)
	for _, tc := range []struct {
		method string
		path   string
		status int
		body   string
	}{
		{http.MethodGet, "/ping", http.StatusOK, `"pong"`},
		{http.MethodGet, "/missing", http.StatusNotFound, `{"error":"Not Found"}`},
		{http.MethodPost, "/ping", http.StatusMethodNotAllowed, `{"error":"Method Not Allowed"}`},
		{http.MethodPut, "/api/budgets/food", http.StatusUnauthorized, `{"error":"missing or invalid access token"}`},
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
	handler := newHandler(blockingBudgetClient{stopped: stopped}, nil, testAuthorization(t), 30*time.Millisecond)
	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/budgets", nil)
	request.Header.Set("Authorization", "Bearer "+testToken(t, "go-learn-auth", time.Now().Add(time.Minute), jwt.SigningMethodHS256))
	handler.ServeHTTP(w, request)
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

const testJWTSecret = "a-test-key-with-at-least-32-bytes"
const testUserID = "fc8b4270-b2f8-48f0-b78c-df6cbe988ae0"

func testAuthorization(t *testing.T) *api.Authorization {
	t.Helper()
	authorization, err := api.NewAuthorization(testJWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	return authorization
}

func testToken(t *testing.T, issuer string, expires time.Time, method jwt.SigningMethod) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, jwt.RegisteredClaims{
		Issuer: issuer, Audience: jwt.ClaimStrings{"go-learn-api"}, Subject: testUserID,
		ExpiresAt: jwt.NewNumericDate(expires),
	}).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestApplicationRoutesRejectInvalidTokens(t *testing.T) {
	now := time.Now()
	handler := newHandler(unusedClient{}, nil, testAuthorization(t), time.Second)
	for _, tc := range []struct{ name, token string }{
		{"missing", ""},
		{"malformed", "invalid"},
		{"expired", testToken(t, "go-learn-auth", now.Add(-time.Minute), jwt.SigningMethodHS256)},
		{"issuer", testToken(t, "other", now.Add(time.Minute), jwt.SigningMethodHS256)},
		{"algorithm", testToken(t, "go-learn-auth", now.Add(time.Minute), jwt.SigningMethodHS512)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/transactions/export.csv", nil)
			if tc.token != "" {
				request.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, request)
			if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("status = %d, headers = %v, body = %s", w.Code, w.Header(), w.Body)
			}
		})
	}
}
