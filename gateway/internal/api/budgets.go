package api

import (
	"net/http"

	ledgerv1 "gateway/ledger/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

func listBudgets(client ledgerv1.LedgerServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result, err := client.ListBudgets(r.Context(), &emptypb.Empty{})
		if err != nil {
			writeRPCError(w, r, "list budgets", err)
			return
		}
		response := make([]BudgetResponse, 0, len(result.GetBudgets()))
		for _, budget := range result.GetBudgets() {
			response = append(response, NewBudgetResponse(budget))
		}
		WriteJSON(w, http.StatusOK, response)
	}
}

func createBudget(client ledgerv1.LedgerServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CreateBudgetRequest
		if err := decodeJSON(http.MaxBytesReader(w, r.Body, 64<<10), &req); err != nil {
			writeBodyError(w, err)
			return
		}
		statusCode := http.StatusCreated
		if r.Method == http.MethodPut {
			category := r.PathValue("category")
			if req.Category != "" && req.Category != category {
				writeError(w, http.StatusBadRequest, "category in the body must match the URL")
				return
			}
			req.Category = category
			statusCode = http.StatusOK
		}

		budget, err := client.SetBudget(r.Context(), req.toRPC())
		if err != nil {
			writeRPCError(w, r, "set budget", err)
			return
		}
		WriteJSON(w, statusCode, NewBudgetResponse(budget))
	}
}
