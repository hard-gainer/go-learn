package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	ledger "ledger/app"
)

func reportSummary(summarize func(context.Context, time.Time, time.Time) ([]ledger.CategoryTotal, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		fromParam, toParam := query.Get("from"), query.Get("to")
		from, fromErr := time.Parse(time.DateOnly, fromParam)
		to, toErr := time.Parse(time.DateOnly, toParam)
		if fromErr != nil || toErr != nil || len(fromParam) != len(time.DateOnly) || len(toParam) != len(time.DateOnly) {
			writeError(w, http.StatusBadRequest, "from and to must be YYYY-MM-DD")
			return
		}

		totals, err := summarize(r.Context(), from, to)
		var invalid *ledger.ValidationError
		switch {
		case r.Context().Err() != nil, errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			writeTimeoutError(w)
		case errors.As(err, &invalid):
			writeError(w, http.StatusBadRequest, invalid.Error())
		case err != nil:
			writeInternalError(w, "get report summary", err)
		default:
			response := make(map[string]float64, len(totals))
			for _, total := range totals {
				response[total.Category] = total.Total
			}
			WriteJSON(w, http.StatusOK, response)
		}
	}
}
