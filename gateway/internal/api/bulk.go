package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	ledger "ledger/app"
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

func bulkTransactions(importTransactions func(context.Context, []ledger.Transaction, int) (ledger.ImportSummary, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workers, err := importWorkerCount(r.URL.Query())
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		var items []json.RawMessage
		if err := decodeSingleJSON(r.Body, &items, "array"); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if items == nil {
			writeError(w, http.StatusBadRequest, "request body must be an array of transactions")
			return
		}

		response := bulkResponse{Errors: make([]bulkFailure, 0)}
		transactions := make([]ledger.Transaction, 0, len(items))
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
			transactions = append(transactions, request.ToDomain())
			originalIndexes = append(originalIndexes, index)
		}

		summary, err := importTransactions(ctx, transactions, workers)
		switch {
		case ctx.Err() != nil, errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeTimeoutError(w)
			return
		case err != nil:
			writeInternalError(w, "import transactions", err)
			return
		}

		response.Accepted = summary.Accepted
		response.Rejected = int64(len(response.Errors)) + summary.Rejected
		for _, failure := range summary.Errors {
			index := originalIndexes[failure.Index]
			response.Errors = append(response.Errors, bulkFailure{Index: index, Error: importFailureMessage(index, failure.Err)})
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

func importFailureMessage(index int, err error) string {
	var invalid *ledger.ValidationError
	switch {
	case errors.As(err, &invalid):
		return invalid.Error()
	case errors.Is(err, ledger.ErrBudgetExceeded):
		return ledger.ErrBudgetExceeded.Error()
	default:
		log.Printf("import transaction at index %d: %v", index, err)
		return "internal server error"
	}
}
