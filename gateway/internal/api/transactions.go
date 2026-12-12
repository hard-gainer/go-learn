package api

import (
	"context"
	"errors"
	"net/http"

	ledger "ledger/app"
)

func listTransactions(list func(context.Context) ([]ledger.Transaction, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		transactions, err := list(r.Context())
		if err != nil {
			writeInternalError(w, "list transactions", err)
			return
		}
		response := make([]TransactionResponse, 0, len(transactions))
		for _, tx := range transactions {
			response = append(response, NewTransactionResponse(tx))
		}
		WriteJSON(w, http.StatusOK, response)
	}
}

func createTransaction(addTransaction func(context.Context, ledger.Transaction) (ledger.Transaction, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CreateTransactionRequest
		if err := decodeJSON(r.Body, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		created, err := addTransaction(r.Context(), req.ToDomain())
		var invalid *ledger.ValidationError
		switch {
		case errors.As(err, &invalid):
			writeError(w, http.StatusBadRequest, invalid.Error())
		case errors.Is(err, ledger.ErrBudgetExceeded):
			writeError(w, http.StatusConflict, ledger.ErrBudgetExceeded.Error())
		case err != nil:
			writeInternalError(w, "add transaction", err)
		default:
			WriteJSON(w, http.StatusCreated, NewTransactionResponse(created))
		}
	}
}
