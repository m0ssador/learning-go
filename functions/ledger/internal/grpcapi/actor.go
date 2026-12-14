package grpcapi

import (
	"context"
	"strconv"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/m0ssador/learning-go/functions/ledger/internal/access"
)

func RequireActor(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "unauthorized")
	}
	id, err := strconv.ParseInt(firstMeta(md, "x-user-id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, status.Error(codes.Unauthenticated, "unauthorized")
	}
	ctx = access.NewContext(ctx, access.Actor{
		UserID: id,
		Admin:  firstMeta(md, "x-user-role") == access.RoleAdmin,
	})
	return handler(ctx, req)
}

func firstMeta(md metadata.MD, key string) string {
	values := md.Get(key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
