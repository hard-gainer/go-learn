package api

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	ledgerv1 "gateway/ledger/v1"
)

const (
	defaultImportWorkers = 4
	maxImportWorkers     = 32
)

type bulkResponse struct {
	Accepted int64         `json:"accepted"`
	Rejected int64         `json:"rejected"`
	Errors   []bulkFailure `json:"errors"`
}

type bulkFailure struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

func bulkTransactions(client ledgerv1.LedgerServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workers, err := importWorkerCount(r.URL.Query())
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		var items []json.RawMessage
		if err := decodeSingleJSON(http.MaxBytesReader(w, r.Body, maxImportBody), &items, "array"); err != nil {
			writeBodyError(w, err)
			return
		}
		if items == nil {
			writeError(w, http.StatusBadRequest, "request body must be an array of transactions")
			return
		}

		response := bulkResponse{Errors: make([]bulkFailure, 0)}
		transactions := make([]*ledgerv1.CreateTransactionRequest, 0, len(items))
		originalIndexes := make([]int, 0, len(items))
		ctx := r.Context()
		for index, item := range items {
			if ctx.Err() != nil {
				writeTimeoutError(w)
				return
			}
			if !bytes.HasPrefix(bytes.TrimSpace(item), []byte("{")) {
				response.Errors = append(response.Errors, bulkFailure{Index: index, Error: "transaction must be a JSON object"})
				continue
			}
			var request CreateTransactionRequest
			if err := json.Unmarshal(item, &request); err != nil {
				response.Errors = append(response.Errors, bulkFailure{Index: index, Error: "invalid JSON: " + err.Error()})
				continue
			}
			transactions = append(transactions, request.toRPC())
			originalIndexes = append(originalIndexes, index)
		}

		summary, err := client.ImportTransactions(ctx, &ledgerv1.ImportTransactionsRequest{
			Transactions: transactions, WorkerCount: int32(workers),
		})
		if err != nil {
			writeRPCError(w, r, "import transactions", err)
			return
		}

		response.Accepted = summary.GetAccepted()
		response.Rejected = int64(len(response.Errors)) + summary.GetRejected()
		for _, failure := range summary.GetErrors() {
			index := failure.GetIndex()
			if index < 0 || index >= int64(len(originalIndexes)) {
				writeInternalError(w, "import transactions", fmt.Errorf("Ledger returned invalid import index %d", index))
				return
			}
			response.Errors = append(response.Errors, bulkFailure{Index: originalIndexes[index], Error: failure.GetError()})
		}
		slices.SortFunc(response.Errors, func(a, b bulkFailure) int { return cmp.Compare(a.Index, b.Index) })
		WriteJSON(w, http.StatusOK, response)
	}
}

func importWorkerCount(query url.Values) (int, error) {
	if !query.Has("workers") {
		return defaultImportWorkers, nil
	}
	workers, err := strconv.Atoi(query.Get("workers"))
	if err != nil || workers < 1 || workers > maxImportWorkers {
		return 0, fmt.Errorf("workers must be an integer from 1 to %d", maxImportWorkers)
	}
	return workers, nil
}
