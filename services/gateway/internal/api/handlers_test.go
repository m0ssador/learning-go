package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	ledgerv1 "github.com/m0ssador/learning-go/functions/gateway/ledger/v1"
)

func TestTransactionsAPI(t *testing.T) {
	fake := &fakeLedger{}
	srv := newGRPCServer(t, fake)
	h := New(srv)

	t.Run("ok", func(t *testing.T) {
		fake.add = func(_ context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
			return &ledgerv1.Transaction{Id: 1, Amount: req.GetAmount(), Category: req.GetCategory(), Description: req.GetDescription(), Date: req.GetDate()}, nil
		}
		fake.listTx = func(context.Context, *emptypb.Empty) (*ledgerv1.ListTransactionsResponse, error) {
			return &ledgerv1.ListTransactionsResponse{Transactions: []*ledgerv1.Transaction{{
				Id: 1, Amount: 450, Category: "еда", Description: "ланч", Date: "2025-09-10",
			}}}, nil
		}
		rr := postAPI(t, h.Transactions, "/api/transactions", `{"amount":450,"category":"еда","description":"ланч","date":"2025-09-10"}`)
		if rr.Code != http.StatusCreated {
			t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
		}
		rr = getAPI(t, h.Transactions, "/api/transactions")
		if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte(`"amount":450`)) {
			t.Fatalf("list %d %s", rr.Code, rr.Body.String())
		}
	})

	t.Run("exceeded", func(t *testing.T) {
		fake.add = func(context.Context, *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
			return nil, status.Error(codes.FailedPrecondition, "budget exceeded")
		}
		rr := postAPI(t, h.Transactions, "/api/transactions", `{"amount":6000,"category":"еда","description":"сверх","date":"2025-09-11"}`)
		assertAPIError(t, rr, http.StatusConflict, "budget exceeded")
	})

	t.Run("bad_json", func(t *testing.T) {
		rr := postAPI(t, h.Transactions, "/api/transactions", `{`)
		assertAPIError(t, rr, http.StatusBadRequest, "invalid json")
	})

	t.Run("invalid", func(t *testing.T) {
		fake.add = func(context.Context, *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
			return nil, status.Error(codes.InvalidArgument, "transaction amount must not be zero")
		}
		rr := postAPI(t, h.Transactions, "/api/transactions", `{"amount":0,"category":"еда","description":"пусто","date":"2025-09-10"}`)
		assertAPIError(t, rr, http.StatusBadRequest, "transaction amount must not be zero")
	})
}

func TestBudgetsAPI(t *testing.T) {
	fake := &fakeLedger{}
	h := New(newGRPCServer(t, fake))

	t.Run("ok", func(t *testing.T) {
		fake.set = func(_ context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
			return &ledgerv1.Budget{Category: req.GetCategory(), Limit: req.GetLimit()}, nil
		}
		fake.listBudgets = func(context.Context, *emptypb.Empty) (*ledgerv1.ListBudgetsResponse, error) {
			return &ledgerv1.ListBudgetsResponse{Budgets: []*ledgerv1.Budget{{Category: "еда", Limit: 5000}}}, nil
		}
		rr := postAPI(t, h.Budgets, "/api/budgets", `{"category":"еда","limit":5000}`)
		if rr.Code != http.StatusCreated {
			t.Fatalf("status %d %s", rr.Code, rr.Body.String())
		}
		rr = getAPI(t, h.Budgets, "/api/budgets")
		if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte(`"limit":5000`)) {
			t.Fatalf("list %d %s", rr.Code, rr.Body.String())
		}
	})

	t.Run("bad_limit", func(t *testing.T) {
		fake.set = func(context.Context, *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
			return nil, status.Error(codes.InvalidArgument, "budget limit must be positive")
		}
		rr := postAPI(t, h.Budgets, "/api/budgets", `{"category":"еда","limit":0}`)
		assertAPIError(t, rr, http.StatusBadRequest, "budget limit must be positive")
	})

	t.Run("aborted", func(t *testing.T) {
		fake.set = func(context.Context, *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
			return nil, status.Error(codes.Aborted, "budget exceeded")
		}
		rr := postAPI(t, h.Budgets, "/api/budgets", `{"category":"еда","limit":1}`)
		assertAPIError(t, rr, http.StatusConflict, "budget exceeded")
	})
}

func TestCSVHTTP(t *testing.T) {
	fake := &fakeLedger{}
	h := New(newGRPCServer(t, fake))

	t.Run("import", func(t *testing.T) {
		fake.importCSV = func(_ context.Context, req *ledgerv1.ImportCSVRequest) (*ledgerv1.ImportTransactionsResponse, error) {
			if req.GetWorkers() != 2 || !bytes.Contains(req.GetContent(), []byte("еда")) {
				t.Fatalf("req workers %d body %q", req.GetWorkers(), req.GetContent())
			}
			return &ledgerv1.ImportTransactionsResponse{Accepted: 1, Rejected: 0, Errors: nil}, nil
		}
		rr := postAPI(t, h.ImportCSV, "/api/transactions/import?workers=2", "amount,category,description,date\n450,еда,ланч,2025-09-10\n")
		if rr.Code != http.StatusOK {
			t.Fatalf("status %d %s", rr.Code, rr.Body.String())
		}
		var body BulkImportResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil || body.Accepted != 1 || len(body.Errors) != 0 {
			t.Fatalf("body %s err %v", rr.Body.String(), err)
		}
	})

	t.Run("export", func(t *testing.T) {
		fake.exportCSV = func(_ context.Context, req *ledgerv1.ExportCSVRequest) (*ledgerv1.ExportCSVResponse, error) {
			if req.GetFrom() != "2025-09-01" || req.GetTo() != "2025-09-30" {
				t.Fatalf("range %s %s", req.GetFrom(), req.GetTo())
			}
			return &ledgerv1.ExportCSVResponse{Content: []byte("amount,category,description,date\n450,еда,ланч,2025-09-10\n")}, nil
		}
		rr := getAPI(t, h.ExportCSV, "/api/transactions/export?from=2025-09-01&to=2025-09-30")
		if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "text/csv; charset=utf-8" {
			t.Fatalf("status %d type %q", rr.Code, rr.Header().Get("Content-Type"))
		}
		if !bytes.Contains(rr.Body.Bytes(), []byte("ланч")) {
			t.Fatalf("body %s", rr.Body.String())
		}
	})
}

func TestBulkAndSummary(t *testing.T) {
	fake := &fakeLedger{}
	h := New(newGRPCServer(t, fake))
	mux := http.NewServeMux()
	mux.HandleFunc("/api/transactions/bulk", h.BulkTransactions)
	mux.HandleFunc("/api/reports/summary", h.Summary)

	t.Run("bulk", func(t *testing.T) {
		fake.bulk = func(_ context.Context, req *ledgerv1.ImportTransactionsRequest) (*ledgerv1.ImportTransactionsResponse, error) {
			if req.GetWorkers() != 2 {
				t.Fatalf("workers %d", req.GetWorkers())
			}
			return &ledgerv1.ImportTransactionsResponse{
				Accepted: 1,
				Rejected: 1,
				Errors:   []*ledgerv1.ImportTransactionError{{Index: 1, Error: "transaction amount must not be zero"}},
			}, nil
		}
		rr := postAPI(t, h.BulkTransactions, "/api/transactions/bulk?workers=2", `[{"amount":89,"category":"транспорт","description":"метро","date":"2025-09-12"},{"amount":0,"category":"еда","description":"пусто","date":"2025-09-10"}]`)
		if rr.Code != http.StatusOK {
			t.Fatalf("status %d %s", rr.Code, rr.Body.String())
		}
		var body BulkImportResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Accepted != 1 || body.Rejected != 1 || len(body.Errors) != 1 || body.Errors[0].Error != "transaction amount must not be zero" {
			t.Fatalf("body %+v", body)
		}
	})

	t.Run("bad_workers", func(t *testing.T) {
		rr := postAPI(t, h.BulkTransactions, "/api/transactions/bulk?workers=0", `[]`)
		assertAPIError(t, rr, http.StatusBadRequest, "invalid workers")
	})

	t.Run("summary", func(t *testing.T) {
		fake.summary = func(_ context.Context, req *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
			if req.GetFrom() != "2025-09-01" || req.GetTo() != "2025-09-30" {
				t.Fatalf("range %s %s", req.GetFrom(), req.GetTo())
			}
			percent := 9.0
			return &ledgerv1.ReportSummaryResponse{
				Categories: []*ledgerv1.CategoryReport{{
					Category: "еда",
					Total:    450,
					Limit:    5000,
					Percent:  &percent,
				}},
				Total: 450,
			}, nil
		}
		rr := getAPI(t, h.Summary, "/api/reports/summary?from=2025-09-01&to=2025-09-30")
		if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte(`"category":"еда"`)) || !bytes.Contains(rr.Body.Bytes(), []byte(`"percent":9`)) || !bytes.Contains(rr.Body.Bytes(), []byte(`"total":450`)) {
			t.Fatalf("summary %d %s", rr.Code, rr.Body.String())
		}
	})

	t.Run("invalid_date", func(t *testing.T) {
		rr := getAPI(t, h.Summary, "/api/reports/summary?from=nope&to=2025-09-30")
		assertAPIError(t, rr, http.StatusBadRequest, "invalid date")
	})

	t.Run("timeout", func(t *testing.T) {
		fake.summary = func(ctx context.Context, _ *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
			<-ctx.Done()
			return nil, status.FromContextError(ctx.Err()).Err()
		}
		handler := RequestTimeout(20 * time.Millisecond)(mux)
		req := httptest.NewRequest(http.MethodGet, "/api/reports/summary?from=2025-09-01&to=2025-09-30", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		assertAPIError(t, rr, http.StatusGatewayTimeout, "request timeout")
	})

	t.Run("internal", func(t *testing.T) {
		fake.summary = func(context.Context, *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
			return nil, status.Error(codes.Internal, "db down")
		}
		rr := getAPI(t, h.Summary, "/api/reports/summary?from=2025-09-01&to=2025-09-30")
		assertAPIError(t, rr, http.StatusInternalServerError, "internal server error")
	})
}

func newGRPCServer(t *testing.T, fake *fakeLedger) ledgerv1.LedgerServiceClient {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gs := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(gs, fake)
	go gs.Serve(lis)
	t.Cleanup(gs.Stop)
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return ledgerv1.NewLedgerServiceClient(conn)
}

type fakeLedger struct {
	ledgerv1.UnimplementedLedgerServiceServer
	add         func(context.Context, *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error)
	listTx      func(context.Context, *emptypb.Empty) (*ledgerv1.ListTransactionsResponse, error)
	set         func(context.Context, *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error)
	listBudgets func(context.Context, *emptypb.Empty) (*ledgerv1.ListBudgetsResponse, error)
	summary     func(context.Context, *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error)
	bulk        func(context.Context, *ledgerv1.ImportTransactionsRequest) (*ledgerv1.ImportTransactionsResponse, error)
	importCSV   func(context.Context, *ledgerv1.ImportCSVRequest) (*ledgerv1.ImportTransactionsResponse, error)
	exportCSV   func(context.Context, *ledgerv1.ExportCSVRequest) (*ledgerv1.ExportCSVResponse, error)
}

func (f *fakeLedger) AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	return f.add(ctx, req)
}
func (f *fakeLedger) ListTransactions(ctx context.Context, req *emptypb.Empty) (*ledgerv1.ListTransactionsResponse, error) {
	return f.listTx(ctx, req)
}
func (f *fakeLedger) SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	return f.set(ctx, req)
}
func (f *fakeLedger) ListBudgets(ctx context.Context, req *emptypb.Empty) (*ledgerv1.ListBudgetsResponse, error) {
	return f.listBudgets(ctx, req)
}
func (f *fakeLedger) GetReportSummary(ctx context.Context, req *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
	return f.summary(ctx, req)
}
func (f *fakeLedger) ImportTransactions(ctx context.Context, req *ledgerv1.ImportTransactionsRequest) (*ledgerv1.ImportTransactionsResponse, error) {
	return f.bulk(ctx, req)
}
func (f *fakeLedger) ImportTransactionsCSV(ctx context.Context, req *ledgerv1.ImportCSVRequest) (*ledgerv1.ImportTransactionsResponse, error) {
	return f.importCSV(ctx, req)
}
func (f *fakeLedger) ExportTransactionsCSV(ctx context.Context, req *ledgerv1.ExportCSVRequest) (*ledgerv1.ExportCSVResponse, error) {
	return f.exportCSV(ctx, req)
}

func postAPI(t *testing.T, handler http.HandlerFunc, url, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, url, bytes.NewReader([]byte(body)))
	rr := httptest.NewRecorder()
	handler(rr, req)
	return rr
}

func getAPI(t *testing.T, handler http.HandlerFunc, url string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	handler(rr, req)
	return rr
}

func assertAPIError(t *testing.T, rr *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	if rr.Code != status {
		t.Fatalf("status %d, want %d, body %s", rr.Code, status, rr.Body.String())
	}
	var body errorBody
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error != message {
		t.Fatalf("error %q, want %q", body.Error, message)
	}
	if got := rr.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type %q", got)
	}
}
