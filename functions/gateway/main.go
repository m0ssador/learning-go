package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/m0ssador/learning-go/functions/gateway/internal/api"
	ledgerv1 "github.com/m0ssador/learning-go/functions/gateway/ledger/v1"
)

func main() {
	addr := os.Getenv("LEDGER_ADDR")
	if addr == "" {
		addr = "localhost:50051"
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("не удалось создать gRPC-клиент Ledger: %v", err)
	}
	defer conn.Close()
	log.Printf("gRPC-клиент Ledger: %s", addr)

	h := api.New(ledgerv1.NewLedgerServiceClient(conn))
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "pong")
	})
	timeout := api.TimeoutFromEnv()
	log.Printf("таймаут запроса %s", timeout)
	apiMux := http.NewServeMux()
	apiMux.HandleFunc("/api/transactions", h.Transactions)
	apiMux.HandleFunc("/api/transactions/bulk", h.BulkTransactions)
	apiMux.HandleFunc("/api/budgets", h.Budgets)
	apiMux.HandleFunc("/api/reports/summary", h.Summary)
	mux.Handle("/api/", api.RequestTimeout(timeout)(apiMux))

	listen := ":8080"
	log.Printf("Gateway listening on %s", listen)
	if err := http.ListenAndServe(listen, api.LogRequests(mux)); err != nil {
		log.Printf("gateway: %v", err)
	}
}
