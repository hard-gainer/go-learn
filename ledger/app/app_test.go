package app_test

import (
	"context"
	"errors"
	"testing"

	"ledger/app"
)

func TestNewHonorsCanceledContext(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://postgres@localhost:5432/cashapp?sslmode=disable")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	svc, closeFn, err := app.New(ctx)
	if closeFn != nil {
		defer closeFn()
	}
	if svc != nil || closeFn != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("New() returned service: %t, close function: %t, error: %v, want a canceled startup", svc != nil, closeFn != nil, err)
	}
}
