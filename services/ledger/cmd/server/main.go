package main

import (
	"context"
	"expvar"
	"log"
	"net"
	"net/http"
	"os"

	"google.golang.org/grpc"

	"github.com/m0ssador/learning-go/services/ledger/app"
	"github.com/m0ssador/learning-go/services/ledger/internal/grpcapi"
	ledgerv1 "github.com/m0ssador/learning-go/services/ledger/ledger/v1"
)

func main() {
	handle, err := app.New(context.Background())
	if err != nil {
		log.Fatalf("не удалось подключиться к базе: %v", err)
	}
	defer handle.Close()
	svc := handle.Service
	go serveMetrics()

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

func serveMetrics() {
	addr := os.Getenv("METRICS_ADDR")
	if addr == "" {
		addr = ":9091"
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", expvar.Handler())
	log.Printf("метрики кэша на %s/metrics", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Printf("metrics: %v", err)
	}
}
