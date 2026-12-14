package grpcapi

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "github.com/m0ssador/learning-go/functions/auth/auth/v1"
	"github.com/m0ssador/learning-go/functions/auth/internal/domain"
	"github.com/m0ssador/learning-go/functions/auth/service"
)

type Server struct {
	authv1.UnimplementedAuthServiceServer
	svc service.Service
}

func New(svc service.Service) *Server {
	return &Server{svc: svc}
}

func (s *Server) Register(ctx context.Context, req *authv1.RegisterRequest) (*authv1.TokenResponse, error) {
	token, err := s.svc.Register(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, statusErr(err)
	}
	return &authv1.TokenResponse{Token: token}, nil
}

func (s *Server) Login(ctx context.Context, req *authv1.LoginRequest) (*authv1.TokenResponse, error) {
	token, err := s.svc.Login(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, statusErr(err)
	}
	return &authv1.TokenResponse{Token: token}, nil
}

func statusErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, "request timeout")
	}
	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, "request timeout")
	}
	var invalid *domain.ValidationError
	if errors.As(err, &invalid) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	if errors.Is(err, domain.ErrEmailTaken) {
		return status.Error(codes.AlreadyExists, "email already registered")
	}
	if errors.Is(err, domain.ErrCredentials) {
		return status.Error(codes.Unauthenticated, "invalid credentials")
	}
	return status.Error(codes.Internal, "internal server error")
}
