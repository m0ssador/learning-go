package main

import (
	"context"
	"log"
	"net"
	"os"

	"google.golang.org/grpc"

	"github.com/m0ssador/learning-go/functions/auth/app"
	authv1 "github.com/m0ssador/learning-go/functions/auth/auth/v1"
	"github.com/m0ssador/learning-go/functions/auth/internal/grpcapi"
)

func main() {
	svc, closeFn, err := app.New(context.Background())
	if err != nil {
		log.Fatalf("не удалось подключиться к базе: %v", err)
	}
	defer closeFn()

	addr := os.Getenv("AUTH_LISTEN_ADDR")
	if addr == "" {
		addr = ":50052"
	}
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("auth listen: %v", err)
	}

	gs := grpc.NewServer()
	authv1.RegisterAuthServiceServer(gs, grpcapi.New(svc))
	log.Printf("Auth gRPC слушает %s", addr)
	if err := gs.Serve(lis); err != nil {
		log.Fatalf("auth grpc: %v", err)
	}
}
