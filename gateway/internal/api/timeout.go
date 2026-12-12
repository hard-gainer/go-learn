package api

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"time"
)

func RequestTimeout(next http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		deadline, _ := ctx.Deadline()
		if r.Body != nil && r.Body != http.NoBody {
			controller := http.NewResponseController(w)
			if controller.SetReadDeadline(deadline) == nil {
				defer func() {
					if ctx.Err() == nil && time.Now().Before(deadline) {
						_ = controller.SetReadDeadline(time.Time{})
					}
				}()
			}
		}

		response := &bufferedResponse{header: make(http.Header)}
		done := make(chan any, 1)
		go func() {
			defer func() { done <- recover() }()
			next.ServeHTTP(response, r.WithContext(ctx))
		}()

		select {
		case failure := <-done:
			if failure != nil {
				panic(failure)
			}
			if ctx.Err() == nil && time.Now().Before(deadline) {
				response.send(w)
				return
			}
		case <-ctx.Done():
		}
		writeTimeoutError(w)
	})
}

func writeTimeoutError(w http.ResponseWriter) {
	writeError(w, http.StatusGatewayTimeout, "request timed out or was canceled")
}

type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *bufferedResponse) Header() http.Header { return w.header }

func (w *bufferedResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *bufferedResponse) Write(data []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.body.Write(data)
}

func (w *bufferedResponse) send(dst http.ResponseWriter) {
	for name, values := range w.header {
		dst.Header()[name] = values
	}
	if w.status != 0 {
		dst.WriteHeader(w.status)
	}
	if w.body.Len() > 0 {
		if _, err := w.body.WriteTo(dst); err != nil {
			log.Printf("write response: %v", err)
		}
	}
}
