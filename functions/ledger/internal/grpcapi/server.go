package grpcapi

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	ledgerv1 "github.com/m0ssador/learning-go/functions/ledger/ledger/v1"
	"github.com/m0ssador/learning-go/functions/ledger/service"
)

type Server struct {
	ledgerv1.UnimplementedLedgerServiceServer
	svc service.Service
}

func New(svc service.Service) *Server {
	return &Server{svc: svc}
}

func (s *Server) AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	created, err := s.svc.AddTransaction(ctx, service.Transaction{
		Amount:      req.GetAmount(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        req.GetDate(),
	})
	if err != nil {
		return nil, statusErr(err)
	}
	return transactionProto(created), nil
}

func (s *Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListTransactionsResponse, error) {
	items, err := s.svc.ListTransactions(ctx)
	if err != nil {
		return nil, statusErr(err)
	}
	out := make([]*ledgerv1.Transaction, 0, len(items))
	for _, tx := range items {
		out = append(out, transactionProto(tx))
	}
	return &ledgerv1.ListTransactionsResponse{Transactions: out}, nil
}

func (s *Server) SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	budget := service.Budget{Category: req.GetCategory(), Limit: req.GetLimit()}
	if err := s.svc.SetBudget(ctx, budget); err != nil {
		return nil, statusErr(err)
	}
	return budgetProto(budget), nil
}

func (s *Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListBudgetsResponse, error) {
	items, err := s.svc.ListBudgets(ctx)
	if err != nil {
		return nil, statusErr(err)
	}
	out := make([]*ledgerv1.Budget, 0, len(items))
	for _, budget := range items {
		out = append(out, budgetProto(budget))
	}
	return &ledgerv1.ListBudgetsResponse{Budgets: out}, nil
}

func (s *Server) GetReportSummary(ctx context.Context, req *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
	from, err := time.Parse(time.DateOnly, req.GetFrom())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid date")
	}
	to, err := time.Parse(time.DateOnly, req.GetTo())
	if err != nil || from.After(to) {
		return nil, status.Error(codes.InvalidArgument, "invalid date")
	}
	totals, err := s.svc.ReportSummary(ctx, from, to)
	if err != nil {
		return nil, statusErr(err)
	}
	if totals == nil {
		totals = map[string]float64{}
	}
	return &ledgerv1.ReportSummaryResponse{Totals: totals}, nil
}

func (s *Server) ImportTransactions(ctx context.Context, req *ledgerv1.ImportTransactionsRequest) (*ledgerv1.ImportTransactionsResponse, error) {
	txs := make([]service.Transaction, 0, len(req.GetTransactions()))
	for _, item := range req.GetTransactions() {
		txs = append(txs, service.Transaction{
			Amount:      item.GetAmount(),
			Category:    item.GetCategory(),
			Description: item.GetDescription(),
			Date:        item.GetDate(),
		})
	}
	summary, err := s.svc.ImportTransactions(ctx, txs, int(req.GetWorkers()))
	if err != nil {
		return nil, statusErr(err)
	}
	failures := make([]*ledgerv1.ImportTransactionError, 0, len(summary.Errors))
	for _, item := range summary.Errors {
		failures = append(failures, &ledgerv1.ImportTransactionError{
			Index: int32(item.Index),
			Error: item.Message,
		})
	}
	return &ledgerv1.ImportTransactionsResponse{
		Accepted: int32(summary.Accepted),
		Rejected: int32(summary.Rejected),
		Errors:   failures,
	}, nil
}

func transactionProto(tx service.Transaction) *ledgerv1.Transaction {
	return &ledgerv1.Transaction{
		Id:          int64(tx.ID),
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
	}
}

func budgetProto(budget service.Budget) *ledgerv1.Budget {
	return &ledgerv1.Budget{
		Category: budget.Category,
		Limit:    budget.Limit,
		Period:   budget.Period,
	}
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
	var invalid *service.ValidationError
	if errors.As(err, &invalid) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	if errors.Is(err, service.ErrBudgetExceeded) {
		return status.Error(codes.FailedPrecondition, "budget exceeded")
	}
	return status.Error(codes.Internal, "internal server error")
}
