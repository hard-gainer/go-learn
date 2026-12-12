package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"gateway/internal/api"
	ledger "ledger/app"
)

// В сервисе Gateway напишите функцию main, которая запускает простой HTTP-сервер на порту
// (например, 8080). Реализуйте обработчик пути /ping, который при GET-запросе возвращает
// JSON-строку “pong” со статусом 200 OK. Это поможет проверить, что сервер запущен и отвечает.

func handlePing(w http.ResponseWriter, r *http.Request) {
	api.WriteJSON(w, http.StatusOK, "pong")
}

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	timeout, err := requestTimeoutFromEnv()
	if err != nil {
		return err
	}
	svc, closeFn, err := ledger.New(ctx)
	if err != nil {
		return fmt.Errorf("Gateway Ledger initialization failed: %w", err)
	}
	defer closeFn()
	return http.ListenAndServe(":8080", newHandler(svc, timeout))
}

func requestTimeoutFromEnv() (time.Duration, error) {
	value := os.Getenv("REQUEST_TIMEOUT")
	if value == "" {
		return 2 * time.Second, nil
	}
	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return 0, fmt.Errorf("REQUEST_TIMEOUT must be a positive duration, for example 2s")
	}
	return timeout, nil
}

func newHandler(svc ledger.Service, timeout time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", handlePing)
	api.RegisterRoutes(mux, svc)
	return logRequests(api.RequestTimeout(api.JSONResponses(mux), timeout))
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() {
			log.Printf("method=%s path=%q duration=%s", r.Method, r.URL.Path, time.Since(start))
		}()

		next.ServeHTTP(w, r)
	})
}
