package api

import (
	"net/http"

	ledgerv1 "gateway/ledger/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

func listTransactions(client ledgerv1.LedgerServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result, err := client.ListTransactions(r.Context(), &emptypb.Empty{})
		if err != nil {
			writeRPCError(w, r, "list transactions", err)
			return
		}
		response := make([]TransactionResponse, 0, len(result.GetTransactions()))
		for _, tx := range result.GetTransactions() {
			response = append(response, NewTransactionResponse(tx))
		}
		WriteJSON(w, http.StatusOK, response)
	}
}

func createTransaction(client ledgerv1.LedgerServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req CreateTransactionRequest
		if err := decodeJSON(http.MaxBytesReader(w, r.Body, 64<<10), &req); err != nil {
			writeBodyError(w, err)
			return
		}

		created, err := client.AddTransaction(r.Context(), req.toRPC())
		if err != nil {
			writeRPCError(w, r, "add transaction", err)
			return
		}
		WriteJSON(w, http.StatusCreated, NewTransactionResponse(created))
	}
}
