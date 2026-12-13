package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	ledgerv1 "gateway/ledger/v1"
)

type CreateTransactionRequest struct {
	RequestID   string    `json:"request_id,omitempty"`
	Amount      float64   `json:"amount"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Date        time.Time `json:"date"`
}

func (req *CreateTransactionRequest) UnmarshalJSON(data []byte) error {
	type request CreateTransactionRequest
	value := struct {
		*request
		Date *string `json:"date"`
	}{request: (*request)(req)}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value.Date == nil {
		return nil
	}

	layout := time.RFC3339
	if len(*value.Date) == len(time.DateOnly) {
		layout = time.DateOnly
	}
	date, err := time.Parse(layout, *value.Date)
	if err != nil {
		return errors.New("date must be YYYY-MM-DD or RFC 3339")
	}
	req.Date = date
	return nil
}

type TransactionResponse struct {
	ID          int       `json:"id"`
	Amount      float64   `json:"amount"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Date        time.Time `json:"date"`
}

type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

func (req CreateTransactionRequest) toRPC() *ledgerv1.CreateTransactionRequest {
	return &ledgerv1.CreateTransactionRequest{
		Amount:      req.Amount,
		RequestId:   req.RequestID,
		Category:    req.Category,
		Description: req.Description,
		Date:        dateString(req.Date),
	}
}

func dateString(date time.Time) string {
	if date.IsZero() {
		return ""
	}
	return date.Format(time.DateOnly)
}

func NewTransactionResponse(tx *ledgerv1.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          int(tx.GetId()),
		Amount:      tx.GetAmount(),
		Category:    tx.GetCategory(),
		Description: tx.GetDescription(),
		Date:        tx.GetDate().AsTime(),
	}
}

func (req CreateBudgetRequest) toRPC() *ledgerv1.CreateBudgetRequest {
	return &ledgerv1.CreateBudgetRequest{
		Category: req.Category,
		Limit:    req.Limit,
	}
}

func NewBudgetResponse(budget *ledgerv1.Budget) BudgetResponse {
	return BudgetResponse{
		Category: budget.GetCategory(),
		Limit:    budget.GetLimit(),
	}
}

func RegisterRoutes(mux *http.ServeMux, client ledgerv1.LedgerServiceClient) {
	const prefix = "/api"

	mux.HandleFunc("GET "+prefix+"/transactions", listTransactions(client))
	mux.HandleFunc("POST "+prefix+"/transactions", createTransaction(client))
	mux.HandleFunc("POST "+prefix+"/transactions/bulk", bulkTransactions(client))
	mux.HandleFunc("POST "+prefix+"/transactions/import.csv", importCSV(client))
	mux.HandleFunc("GET "+prefix+"/transactions/export.csv", exportCSV(client))
	mux.HandleFunc("GET "+prefix+"/budgets", listBudgets(client))
	mux.HandleFunc("POST "+prefix+"/budgets", createBudget(client))
	mux.HandleFunc("PUT "+prefix+"/budgets/{category}", createBudget(client))
	mux.HandleFunc("GET "+prefix+"/reports/summary", reportSummary(client))
}
