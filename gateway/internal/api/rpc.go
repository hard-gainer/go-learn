package api

import (
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func writeRPCError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	if r.Context().Err() != nil {
		writeTimeoutError(w)
		return
	}
	rpcStatus := status.Convert(err)
	switch rpcStatus.Code() {
	case codes.InvalidArgument:
		writeError(w, http.StatusBadRequest, rpcStatus.Message())
	case codes.FailedPrecondition, codes.Aborted:
		writeError(w, http.StatusConflict, rpcStatus.Message())
	case codes.DeadlineExceeded:
		writeTimeoutError(w)
	default:
		writeInternalError(w, operation, err)
	}
}
