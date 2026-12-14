package api

import (
	"context"
	"strconv"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func ForwardActor(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	if id, ok := UserID(ctx); ok {
		role := RoleUser
		if IsAdmin(ctx) {
			role = RoleAdmin
		}
		ctx = metadata.AppendToOutgoingContext(ctx,
			"x-user-id", strconv.FormatInt(id, 10),
			"x-user-role", role,
		)
	}
	return invoker(ctx, method, req, reply, cc, opts...)
}
