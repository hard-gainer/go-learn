package api

import (
	"io"
	"mime"
	"net/http"

	ledgerv1 "gateway/ledger/v1"

	"google.golang.org/protobuf/types/known/emptypb"
)

const maxImportBody = 2 << 20

func importCSV(client ledgerv1.LedgerServiceClient) http.HandlerFunc {
	type csvFailure struct {
		Line  int64  `json:"line"`
		Error string `json:"error"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		body := http.MaxBytesReader(w, r.Body, maxImportBody)
		format, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if format != "text/csv" && format != "application/octet-stream" {
			writeError(w, http.StatusUnsupportedMediaType, "send a UTF-8 CSV file with Content-Type: text/csv")
			return
		}
		data, err := io.ReadAll(body)
		if err != nil {
			writeBodyError(w, err)
			return
		}
		result, err := client.ImportCSV(r.Context(), &ledgerv1.ImportCSVRequest{Data: data})
		if err != nil {
			writeRPCError(w, r, "import CSV", err)
			return
		}
		failures := make([]csvFailure, 0, len(result.GetErrors()))
		for _, failure := range result.GetErrors() {
			failures = append(failures, csvFailure{Line: failure.GetIndex(), Error: failure.GetError()})
		}
		WriteJSON(w, http.StatusOK, map[string]any{
			"accepted": result.GetAccepted(), "rejected": result.GetRejected(), "errors": failures,
		})
	}
}

func exportCSV(client ledgerv1.LedgerServiceClient) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result, err := client.ExportCSV(r.Context(), &emptypb.Empty{})
		if err != nil {
			writeRPCError(w, r, "export CSV", err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="transactions.csv"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(result.GetData())
	}
}
