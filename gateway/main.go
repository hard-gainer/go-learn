package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	authv1 "gateway/auth/v1"
	"gateway/internal/api"
	ledgerv1 "gateway/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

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
	authorization, err := api.NewAuthorization(os.Getenv("JWT_SECRET"))
	if err != nil {
		return err
	}
	ledgerAddress := envOrDefault("LEDGER_ADDR", "localhost:50051")
	ledger, err := connect(ctx, ledgerAddress, ledgerv1.LedgerService_ServiceDesc.ServiceName)
	if err != nil {
		return err
	}
	defer ledger.Close()
	authAddress := envOrDefault("AUTH_ADDR", "localhost:50052")
	auth, err := connect(ctx, authAddress, authv1.AuthService_ServiceDesc.ServiceName)
	if err != nil {
		return err
	}
	defer auth.Close()
	server := &http.Server{
		Addr:              ":8080",
		Handler:           newHandler(ledgerv1.NewLedgerServiceClient(ledger), authv1.NewAuthServiceClient(auth), authorization, timeout),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	log.Printf("Gateway listening on %s", server.Addr)
	return server.ListenAndServe()
}

func connect(ctx context.Context, address, service string) (*grpc.ClientConn, error) {
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(64<<20)))
	if err != nil {
		return nil, fmt.Errorf("create gRPC client for %s: %w", service, err)
	}
	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	health, err := healthpb.NewHealthClient(conn).Check(startup, &healthpb.HealthCheckRequest{
		Service: service,
	}, grpc.WaitForReady(true))
	if err != nil || health.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		_ = conn.Close()
		if err != nil {
			return nil, fmt.Errorf("connect to %s at %s: %w", service, address, err)
		}
		return nil, fmt.Errorf("%s at %s is not serving: %s", service, address, health.GetStatus())
	}
	return conn, nil
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func requestTimeoutFromEnv() (time.Duration, error) {
	value := envOrDefault("REQUEST_TIMEOUT", "10s")
	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return 0, fmt.Errorf("REQUEST_TIMEOUT must be a positive duration, for example 10s")
	}
	return timeout, nil
}

func newHandler(ledger ledgerv1.LedgerServiceClient, auth authv1.AuthServiceClient, authorization *api.Authorization, timeout time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, _ *http.Request) {
		api.WriteJSON(w, http.StatusOK, "pong")
	})
	api.RegisterAuthRoutes(mux, auth)
	protected := http.NewServeMux()
	api.RegisterRoutes(protected, ledger)
	mux.Handle("/api/", authorization.Require(protected))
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
