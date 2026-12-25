package cached

import (
	"context"
	"time"

	"github.com/m0ssador/learning-go/services/ledger/internal/cache"
	"github.com/m0ssador/learning-go/services/ledger/internal/domain"
)

type Expenses struct {
	next  domain.ExpenseRepository
	cache *cache.Store
}

func NewExpenses(next domain.ExpenseRepository, store *cache.Store) *Expenses {
	return &Expenses{next: next, cache: store}
}

func (r *Expenses) Add(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	saved, err := r.next.Add(ctx, tx)
	if err != nil {
		return domain.Transaction{}, err
	}
	r.cache.Bump(ctx, userReportVersion(saved.UserID), adminReportVersion)
	return saved, nil
}

func (r *Expenses) List(ctx context.Context) ([]domain.Transaction, error) {
	return r.next.List(ctx)
}

func (r *Expenses) SumByCategory(ctx context.Context, category string) (float64, error) {
	return r.next.SumByCategory(ctx, category)
}

func (r *Expenses) Categories(ctx context.Context, from, to time.Time) ([]domain.SpendKey, error) {
	return r.next.Categories(ctx, from, to)
}

func (r *Expenses) SumBetween(ctx context.Context, userID int64, category string, from, to time.Time) (float64, error) {
	return r.next.SumBetween(ctx, userID, category, from, to)
}

func (r *Expenses) Summary(ctx context.Context, from, to time.Time) ([]domain.SummaryItem, error) {
	return r.next.Summary(ctx, from, to)
}

func Clear(ctx context.Context, store *cache.Store) {
	store.DropPrefix(ctx, "budgets:")
	store.DropPrefix(ctx, "report:")
}
