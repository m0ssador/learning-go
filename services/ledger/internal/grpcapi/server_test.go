package grpcapi

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/m0ssador/learning-go/services/ledger/internal/access"
	"github.com/m0ssador/learning-go/services/ledger/internal/domain"
	ledgerv1 "github.com/m0ssador/learning-go/services/ledger/ledger/v1"
	"github.com/m0ssador/learning-go/services/ledger/service"
)

func userCtx() context.Context {
	return access.NewContext(context.Background(), access.Actor{UserID: 1})
}

func TestAddTransactionMapsErrors(t *testing.T) {
	budgets := &memBudgets{items: map[string]domain.Budget{
		"1:еда": {UserID: 1, Category: "еда", Limit: 100},
	}}
	srv := New(service.New(budgets, &memExpenses{}, nil))

	_, err := srv.AddTransaction(userCtx(), &ledgerv1.CreateTransactionRequest{
		Amount: 0, Category: "еда", Date: "2025-09-10",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code %v", status.Code(err))
	}

	_, err = srv.AddTransaction(userCtx(), &ledgerv1.CreateTransactionRequest{
		Amount: 150, Category: "еда", Date: "2025-09-10",
	})
	if status.Code(err) != codes.FailedPrecondition || status.Convert(err).Message() != "budget exceeded" {
		t.Fatalf("err %v", err)
	}

	created, err := srv.AddTransaction(userCtx(), &ledgerv1.CreateTransactionRequest{
		Amount: 40, Category: "еда", Description: "хлеб", Date: "2025-09-10",
	})
	if err != nil || created.GetId() == 0 || created.GetAmount() != 40 {
		t.Fatalf("created %+v err %v", created, err)
	}
}

func TestImportCancel(t *testing.T) {
	srv := New(service.New(&memBudgets{items: map[string]domain.Budget{}}, &memExpenses{}, nil))
	ctx, cancel := context.WithCancel(userCtx())
	cancel()
	_, err := srv.ImportTransactions(ctx, &ledgerv1.ImportTransactionsRequest{
		Transactions: []*ledgerv1.CreateTransactionRequest{{Amount: 10, Category: "еда", Date: "2025-09-10"}},
		Workers:      1,
	})
	if status.Code(err) != codes.Canceled {
		t.Fatalf("code %v err %v", status.Code(err), err)
	}
}

type memBudgets struct {
	mu    sync.Mutex
	items map[string]domain.Budget
}

func (m *memBudgets) Save(ctx context.Context, budget domain.Budget) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.items == nil {
		m.items = map[string]domain.Budget{}
	}
	m.items[strconv.FormatInt(budget.UserID, 10)+":"+budget.Category] = budget
	return nil
}

func (m *memBudgets) GetByCategory(ctx context.Context, category string) (domain.Budget, error) {
	if err := ctx.Err(); err != nil {
		return domain.Budget{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	actor, err := access.From(ctx)
	if err != nil {
		return domain.Budget{}, err
	}
	budget, ok := m.items[strconv.FormatInt(actor.UserID, 10)+":"+category]
	if !ok {
		return domain.Budget{}, domain.ErrNotFound
	}
	return budget, nil
}

func (m *memBudgets) List(ctx context.Context) ([]domain.Budget, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Budget, 0, len(m.items))
	for _, budget := range m.items {
		out = append(out, budget)
	}
	return out, nil
}

type memExpenses struct {
	mu    sync.Mutex
	items []domain.Transaction
	next  int
}

func (m *memExpenses) Add(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if err := ctx.Err(); err != nil {
		return domain.Transaction{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	tx.ID = m.next
	m.items = append(m.items, tx)
	return tx, nil
}

func (m *memExpenses) List(ctx context.Context) ([]domain.Transaction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Transaction, len(m.items))
	copy(out, m.items)
	return out, nil
}

func (m *memExpenses) SumByCategory(ctx context.Context, category string) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var sum float64
	actor, err := access.From(ctx)
	if err != nil {
		return 0, err
	}
	for _, tx := range m.items {
		if tx.UserID == actor.UserID && tx.Category == category {
			sum += tx.Amount
		}
	}
	return sum, nil
}

func (m *memExpenses) Categories(context.Context, time.Time, time.Time) ([]domain.SpendKey, error) {
	return nil, nil
}
func (m *memExpenses) SumBetween(context.Context, int64, string, time.Time, time.Time) (float64, error) {
	return 0, nil
}
func (m *memExpenses) Summary(context.Context, time.Time, time.Time) ([]domain.SummaryItem, error) {
	return nil, nil
}
