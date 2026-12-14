package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	authv1 "github.com/m0ssador/learning-go/functions/gateway/auth/v1"
	"github.com/m0ssador/learning-go/functions/gateway/internal/api"
	ledgerv1 "github.com/m0ssador/learning-go/functions/gateway/ledger/v1"
)

func main() {
	addr := os.Getenv("LEDGER_ADDR")
	if addr == "" {
		addr = "localhost:50051"
	}
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(api.ForwardActor),
	)
	if err != nil {
		log.Fatalf("не удалось создать gRPC-клиент Ledger: %v", err)
	}
	defer conn.Close()
	log.Printf("gRPC-клиент Ledger: %s", addr)

	authAddr := os.Getenv("AUTH_ADDR")
	if authAddr == "" {
		authAddr = "localhost:50052"
	}
	authConn, err := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("не удалось создать gRPC-клиент Auth: %v", err)
	}
	defer authConn.Close()
	log.Printf("gRPC-клиент Auth: %s", authAddr)

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		log.Fatal("JWT_SECRET пуст")
	}

	h := api.New(ledgerv1.NewLedgerServiceClient(conn))
	authH := api.NewAuth(authv1.NewAuthServiceClient(authConn))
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
	authMux := http.NewServeMux()
	authMux.HandleFunc("/api/auth/register", authH.Register)
	authMux.HandleFunc("/api/auth/login", authH.Login)
	apiMux := http.NewServeMux()
	apiMux.HandleFunc("/api/transactions", h.Transactions)
	apiMux.HandleFunc("/api/transactions/bulk", h.BulkTransactions)
	apiMux.HandleFunc("/api/transactions/import", h.ImportCSV)
	apiMux.HandleFunc("/api/transactions/export", h.ExportCSV)
	apiMux.HandleFunc("/api/budgets", h.Budgets)
	apiMux.HandleFunc("/api/reports/summary", h.Summary)
	mux.Handle("/api/auth/", api.RequestTimeout(timeout)(authMux))
	mux.Handle("/api/", api.RequestTimeout(timeout)(api.RequireJWT([]byte(secret))(apiMux)))
	api.MountSwagger(mux)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	listen := ":" + port
	log.Printf("Gateway listening on %s", listen)
	if err := http.ListenAndServe(listen, api.LogRequests(mux)); err != nil {
		log.Printf("gateway: %v", err)
	}
}
