package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"

	"ledger/app"
	"ledger/internal/rpc"
	ledgerv1 "ledger/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func runGRPC(ctx context.Context) error {
	svc, closeFn, err := app.New(ctx)
	if err != nil {
		return fmt.Errorf("Ledger startup failed: %w", err)
	}
	defer closeFn()

	port := os.Getenv("LEDGER_PORT")
	if port == "" {
		port = "50051"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("0.0.0.0", port))
	if err != nil {
		return fmt.Errorf("listen for Ledger gRPC: %w", err)
	}
	defer listener.Close()

	server := grpc.NewServer(grpc.MaxRecvMsgSize(rpc.MaxRequestSize), grpc.UnaryInterceptor(rpc.RequireOwner))
	ledgerv1.RegisterLedgerServiceServer(server, rpc.New(svc, svc.Reports))
	healthServer := health.NewServer()
	healthServer.SetServingStatus(ledgerv1.LedgerService_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(server, healthServer)
	log.Printf("Ledger gRPC listening on %s", listener.Addr())
	return server.Serve(listener)
}
