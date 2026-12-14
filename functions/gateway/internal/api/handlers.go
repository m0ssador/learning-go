package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	ledgerv1 "github.com/m0ssador/learning-go/functions/gateway/ledger/v1"
)

const defaultBulkWorkers = 4

type Handler struct {
	client ledgerv1.LedgerServiceClient
}

func New(client ledgerv1.LedgerServiceClient) *Handler {
	return &Handler{client: client}
}

func (h *Handler) Transactions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		h.createTransaction(w, r)
	case http.MethodGet:
		h.listTransactions(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) Budgets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		h.createBudget(w, r)
	case http.MethodGet:
		h.listBudgets(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	created, err := h.client.AddTransaction(r.Context(), req.proto())
	if err != nil {
		writeRPCError(w, err, "add transaction")
		return
	}
	writeJSON(w, http.StatusCreated, transactionFromProto(created))
}

func (h *Handler) BulkTransactions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var reqs []CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&reqs); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	workers := defaultBulkWorkers
	if raw := r.URL.Query().Get("workers"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid workers")
			return
		}
		workers = n
	}

	items := make([]*ledgerv1.CreateTransactionRequest, 0, len(reqs))
	for _, req := range reqs {
		items = append(items, req.proto())
	}
	summary, err := h.client.ImportTransactions(r.Context(), &ledgerv1.ImportTransactionsRequest{
		Transactions: items,
		Workers:      int32(workers),
	})
	if err != nil {
		writeRPCError(w, err, "import transactions")
		return
	}
	writeJSON(w, http.StatusOK, bulkFromProto(summary))
}

func (h *Handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	resp, err := h.client.ListTransactions(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeRPCError(w, err, "list transactions")
		return
	}
	out := make([]TransactionResponse, 0, len(resp.GetTransactions()))
	for _, tx := range resp.GetTransactions() {
		out = append(out, transactionFromProto(tx))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) createBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	budget, err := h.client.SetBudget(r.Context(), req.proto())
	if err != nil {
		writeRPCError(w, err, "set budget")
		return
	}
	writeJSON(w, http.StatusCreated, budgetFromProto(budget))
}

func (h *Handler) listBudgets(w http.ResponseWriter, r *http.Request) {
	resp, err := h.client.ListBudgets(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeRPCError(w, err, "list budgets")
		return
	}
	out := make([]BudgetResponse, 0, len(resp.GetBudgets()))
	for _, budget := range resp.GetBudgets() {
		out = append(out, budgetFromProto(budget))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	from, err := time.Parse(time.DateOnly, r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid date")
		return
	}
	to, err := time.Parse(time.DateOnly, r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid date")
		return
	}
	if from.After(to) {
		writeError(w, http.StatusBadRequest, "invalid date")
		return
	}

	resp, err := h.client.GetReportSummary(r.Context(), &ledgerv1.ReportSummaryRequest{
		From: from.Format(time.DateOnly),
		To:   to.Format(time.DateOnly),
	})
	if err != nil {
		writeRPCError(w, err, "report summary")
		return
	}
	totals := resp.GetTotals()
	if totals == nil {
		totals = map[string]float64{}
	}
	writeJSON(w, http.StatusOK, totals)
}

func writeRPCError(w http.ResponseWriter, err error, what string) {
	log.Printf("%s: %v", what, err)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		writeError(w, http.StatusGatewayTimeout, "request timeout")
		return
	}
	st, ok := status.FromError(err)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	switch st.Code() {
	case codes.InvalidArgument:
		writeError(w, http.StatusBadRequest, st.Message())
	case codes.Unauthenticated:
		writeError(w, http.StatusUnauthorized, st.Message())
	case codes.AlreadyExists:
		writeError(w, http.StatusConflict, st.Message())
	case codes.FailedPrecondition, codes.Aborted:
		writeError(w, http.StatusConflict, "budget exceeded")
	case codes.DeadlineExceeded, codes.Canceled:
		writeError(w, http.StatusGatewayTimeout, "request timeout")
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}
