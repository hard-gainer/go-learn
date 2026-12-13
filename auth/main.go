package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	authv1 "auth/auth/v1"
	"auth/internal/account"
	"auth/internal/postgres"
	"auth/internal/rpc"

	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ttl := time.Hour
	if value := os.Getenv("JWT_TTL"); value != "" {
		var err error
		ttl, err = time.ParseDuration(value)
		if err != nil {
			return errors.New("JWT_TTL must be a duration, for example 1h")
		}
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL must point to PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return errors.New("could not open PostgreSQL pool")
	}
	defer db.Close()
	db.SetMaxOpenConns(5)
	accounts, err := account.New(postgres.Users{DB: db}, os.Getenv("JWT_SECRET"), ttl)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return errors.New("could not connect to PostgreSQL")
	}
	port := os.Getenv("AUTH_PORT")
	if port == "" {
		port = "50052"
	}
	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("listen for Auth gRPC: %w", err)
	}
	defer listener.Close()

	server := grpc.NewServer(grpc.MaxRecvMsgSize(16 << 10))
	authv1.RegisterAuthServiceServer(server, rpc.Server{Accounts: accounts})
	healthServer := health.NewServer()
	healthServer.SetServingStatus(authv1.AuthService_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(server, healthServer)
	log.Printf("Auth gRPC listening on %s", listener.Addr())
	return server.Serve(listener)
}
