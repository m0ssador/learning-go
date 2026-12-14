package main

import (
	"context"
	"log"
	"net"
	"os"

	"google.golang.org/grpc"

	"github.com/m0ssador/learning-go/functions/ledger/app"
	"github.com/m0ssador/learning-go/functions/ledger/internal/grpcapi"
	ledgerv1 "github.com/m0ssador/learning-go/functions/ledger/ledger/v1"
)

func main() {
	svc, closeFn, err := app.New(context.Background())
	if err != nil {
		log.Fatalf("не удалось подключиться к базе: %v", err)
	}
	defer closeFn()

	addr := os.Getenv("LEDGER_LISTEN_ADDR")
	if addr == "" {
		addr = os.Getenv("LEDGER_ADDR")
	}
	if addr == "" {
		addr = ":50051"
	}
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("ledger listen: %v", err)
	}

	gs := grpc.NewServer(grpc.UnaryInterceptor(grpcapi.RequireActor))
	ledgerv1.RegisterLedgerServiceServer(gs, grpcapi.New(svc))
	log.Printf("Ledger gRPC слушает %s", addr)
	if err := gs.Serve(lis); err != nil {
		log.Fatalf("ledger grpc: %v", err)
	}
}
