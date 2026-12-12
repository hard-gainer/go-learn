package api

import (
	"context"
	"errors"
	"net/http"

	ledger "ledger/app"
)

func listBudgets(list func(context.Context) ([]ledger.Budget, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		budgets, err := list(r.Context())
		if err != nil {
			writeInternalError(w, "list budgets", err)
			return
		}
		response := make([]BudgetResponse, 0, len(budgets))
		for _, budget := range budgets {
			response = append(response, NewBudgetResponse(budget))
		}
		WriteJSON(w, http.StatusOK, response)
	}
}

func createBudget(setBudget func(context.Context, ledger.Budget) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CreateBudgetRequest
		if err := decodeJSON(r.Body, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		budget := req.ToDomain()
		err := setBudget(r.Context(), budget)
		var invalid *ledger.ValidationError
		switch {
		case errors.As(err, &invalid):
			writeError(w, http.StatusBadRequest, invalid.Error())
		case err != nil:
			writeInternalError(w, "set budget", err)
		default:
			WriteJSON(w, http.StatusCreated, NewBudgetResponse(budget))
		}
	}
}
