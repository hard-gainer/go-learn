package rpc

import (
	"context"
	"regexp"

	"ledger/internal/domain"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var userIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func RequireOwner(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if info.FullMethod == "/grpc.health.v1.Health/Check" {
		return handler(ctx, req)
	}
	id := metadata.ValueFromIncomingContext(ctx, "user-id")
	if len(id) != 1 || !userIDPattern.MatchString(id[0]) {
		return nil, status.Error(codes.Unauthenticated, "a valid user ID is required")
	}
	return handler(domain.WithOwner(ctx, id[0]), req)
}

const MaxRequestSize = 8 << 20
