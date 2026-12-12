package api

import (
	"net/http"

	ledgerv1 "gateway/ledger/v1"
)

func reportSummary(client ledgerv1.LedgerServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		result, err := client.GetReportSummary(r.Context(), &ledgerv1.ReportSummaryRequest{From: query.Get("from"), To: query.Get("to")})
		if err != nil {
			writeRPCError(w, r, "get report summary", err)
			return
		}
		totals := result.GetTotals()
		if totals == nil {
			totals = map[string]float64{}
		}
		WriteJSON(w, http.StatusOK, totals)
	}
}
