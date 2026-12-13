package rpc

import (
	"context"
	"errors"
	"log"

	authv1 "auth/auth/v1"
	"auth/internal/account"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	authv1.UnimplementedAuthServiceServer
	Accounts *account.Service
}

func (s Server) Register(ctx context.Context, req *authv1.Credentials) (*authv1.Session, error) {
	return response(s.Accounts.Register(ctx, req.GetEmail(), req.GetPassword()))
}

func (s Server) Login(ctx context.Context, req *authv1.Credentials) (*authv1.Session, error) {
	return response(s.Accounts.Login(ctx, req.GetEmail(), req.GetPassword()))
}

func response(session account.Session, err error) (*authv1.Session, error) {
	switch {
	case err == nil:
		return &authv1.Session{UserId: session.UserID, AccessToken: session.AccessToken, ExpiresIn: session.ExpiresIn}, nil
	case errors.Is(err, account.ErrInvalidInput):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, account.ErrInvalidCredentials):
		return nil, status.Error(codes.Unauthenticated, err.Error())
	case errors.Is(err, account.ErrEmailInUse):
		return nil, status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return nil, status.FromContextError(err).Err()
	default:
		log.Printf("account operation: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}
}
