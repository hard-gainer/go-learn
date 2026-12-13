package api

import (
	"net/http"

	ledgerv1 "gateway/ledger/v1"
)

type reportCategory struct {
	Category          string   `json:"category"`
	Spent             float64  `json:"spent"`
	Budget            *float64 `json:"budget"`
	BudgetUsedPercent *float64 `json:"budget_used_percent"`
}

func reportSummary(client ledgerv1.LedgerServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		from, to := query.Get("from"), query.Get("to")
		result, err := client.GetReportSummary(r.Context(), &ledgerv1.ReportSummaryRequest{From: from, To: to})
		if err != nil {
			writeRPCError(w, r, "get report summary", err)
			return
		}
		categories := make([]reportCategory, 0, len(result.GetCategories()))
		for _, category := range result.GetCategories() {
			categories = append(categories, reportCategory{
				Category: category.GetCategory(), Spent: category.GetSpent(),
				Budget: category.Budget, BudgetUsedPercent: category.BudgetUsedPercent,
			})
		}
		if cacheStatus := result.GetCacheStatus(); cacheStatus != "" {
			w.Header().Set("X-Cache", cacheStatus)
		}
		WriteJSON(w, http.StatusOK, map[string]any{
			"from": from, "to": to, "total_expenses": result.GetTotalExpenses(), "categories": categories,
		})
	}
}
