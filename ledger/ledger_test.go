package main_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	ledger "ledger/app"
	"ledger/testutil"
)

const testMigration = "migrations/00001_create_budgets_and_expenses.up.sql"

func TestTransactionValidation(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		tx      ledger.Transaction
		wantErr bool
	}{
		{"valid", ledger.Transaction{Amount: 50, Category: "food", Description: "lunch"}, false},
		{"zero amount", ledger.Transaction{Category: "food", Description: "lunch"}, true},
		{"negative amount", ledger.Transaction{Amount: -1, Category: "food", Description: "lunch"}, true},
		{"missing category", ledger.Transaction{Amount: 50, Description: "lunch"}, true},
		{"missing description", ledger.Transaction{Amount: 50, Category: "food"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if err := tc.tx.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, want an error: %t", err, tc.wantErr)
			}
		})
	}
}

func TestBudgetValidation(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		limit    float64
		category string
		wantErr  bool
	}{
		{"positive limit", 50, "food", false},
		{"zero limit", 0, "food", true},
		{"negative limit", -1, "food", true},
		{"empty category", 50, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			budget := ledger.Budget{Limit: tc.limit, Category: tc.category}
			if err := budget.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, want an error: %t", err, tc.wantErr)
			}
		})
	}
}

func TestServiceBudgetLimit(t *testing.T) {
	svc := testutil.NewService(t, testMigration)
	ctx := t.Context()
	if err := svc.SetBudget(ctx, ledger.Budget{Category: "еда", Limit: 5000}); err != nil {
		t.Fatal(err)
	}

	created, err := svc.AddTransaction(ctx, ledger.Transaction{
		Amount: 3000, Category: "еда", Description: "продукты", Date: time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("transaction within the budget: %v", err)
	}
	before, err := svc.ListTransactions(ctx)
	if err != nil || len(before) != 1 || before[0] != created || created.ID == 0 {
		t.Fatalf("stored transactions = %+v, want [%+v], error = %v", before, created, err)
	}

	_, err = svc.AddTransaction(ctx, ledger.Transaction{
		Amount: 2500, Category: "еда", Description: "ужин",
	})
	if !errors.Is(err, ledger.ErrBudgetExceeded) {
		t.Fatalf("adding above the limit: error = %v, want ErrBudgetExceeded", err)
	}
	after, err := svc.ListTransactions(ctx)
	if err != nil || !slices.Equal(before, after) {
		t.Fatalf("stored transactions after rejection = %+v, want %+v, error = %v", after, before, err)
	}
}

func TestServiceBudgetLimitUsesPersistedPrecision(t *testing.T) {
	svc := testutil.NewService(t, testMigration)
	ctx := t.Context()
	if err := svc.SetBudget(ctx, ledger.Budget{Category: "food", Limit: 0.30}); err != nil {
		t.Fatal(err)
	}
	tx := ledger.Transaction{Category: "food", Description: "test expense", Date: time.Now()}
	for _, amount := range []float64{0.095, 0.20} {
		tx.Amount = amount
		if _, err := svc.AddTransaction(ctx, tx); err != nil {
			t.Fatalf("transaction for %v within the budget: %v", amount, err)
		}
	}
	tx.Amount = 0.005
	if _, err := svc.AddTransaction(ctx, tx); !errors.Is(err, ledger.ErrBudgetExceeded) {
		t.Fatalf("adding %v above the limit: error = %v, want ErrBudgetExceeded", tx.Amount, err)
	}
}

func TestServiceUpsertsBudgets(t *testing.T) {
	svc := testutil.NewService(t, testMigration)
	ctx := t.Context()
	for _, budget := range []ledger.Budget{
		{Category: "travel", Limit: 50},
		{Category: "food", Limit: 20},
		{Category: "food", Limit: 75.25},
	} {
		if err := svc.SetBudget(ctx, budget); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.SetBudget(ctx, ledger.Budget{Category: "food", Limit: 0}); err == nil {
		t.Fatal("invalid budget was accepted")
	}
	want := []ledger.Budget{{Category: "food", Limit: 75.25}, {Category: "travel", Limit: 50}}
	if got, err := svc.ListBudgets(ctx); err != nil || !slices.Equal(got, want) {
		t.Fatalf("budgets = %v, want %v, error = %v", got, want, err)
	}
}

func TestServiceListsTransactionsNewestFirst(t *testing.T) {
	svc := testutil.NewService(t, testMigration)
	ctx := t.Context()
	if _, err := svc.AddTransaction(ctx, ledger.Transaction{Category: "food", Description: "invalid amount"}); err == nil {
		t.Fatal("invalid transaction was accepted")
	}
	newest := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	var created []ledger.Transaction
	for _, date := range []time.Time{newest, newest.AddDate(0, 0, -1), newest} {
		tx, err := svc.AddTransaction(ctx, ledger.Transaction{Amount: 0.10, Category: "food", Description: "lunch", Date: date})
		if err != nil {
			t.Fatalf("add transaction without budget: %v", err)
		}
		created = append(created, tx)
	}
	want := []ledger.Transaction{created[2], created[0], created[1]}
	if got, err := svc.ListTransactions(ctx); err != nil || !slices.Equal(got, want) {
		t.Fatalf("transactions = %v, want %v, error = %v", got, want, err)
	}
}
