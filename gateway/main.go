package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"time"

	"gateway/internal/api"
	ledgerv1 "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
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
	address := os.Getenv("LEDGER_ADDR")
	if address == "" {
		address = "localhost:50051"
	}
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(math.MaxInt32)))
	if err != nil {
		return fmt.Errorf("create Ledger gRPC client: %w", err)
	}
	defer conn.Close()
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	health, err := healthpb.NewHealthClient(conn).Check(startup, &healthpb.HealthCheckRequest{
		Service: ledgerv1.LedgerService_ServiceDesc.ServiceName,
	}, grpc.WaitForReady(true))
	cancel()
	if err != nil {
		return fmt.Errorf("connect to Ledger at %s: %w", address, err)
	}
	if health.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("Ledger at %s is not serving: %s", address, health.GetStatus())
	}
	log.Printf("Gateway connected to Ledger at %s", address)
	return http.ListenAndServe(":8080", newHandler(ledgerv1.NewLedgerServiceClient(conn), timeout))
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

func newHandler(client ledgerv1.LedgerServiceClient, timeout time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", handlePing)
	api.RegisterRoutes(mux, client)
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
