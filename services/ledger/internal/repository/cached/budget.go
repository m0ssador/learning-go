package cached

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/m0ssador/learning-go/services/ledger/internal/access"
	"github.com/m0ssador/learning-go/services/ledger/internal/cache"
	"github.com/m0ssador/learning-go/services/ledger/internal/domain"
)

const budgetsTTL = 30 * time.Second

type Budgets struct {
	next  domain.BudgetRepository
	cache *cache.Store
}

func NewBudgets(next domain.BudgetRepository, store *cache.Store) *Budgets {
	return &Budgets{next: next, cache: store}
}

func (r *Budgets) Save(ctx context.Context, budget domain.Budget) error {
	if err := r.next.Save(ctx, budget); err != nil {
		return err
	}
	r.cache.Del(ctx, userBudgetKey(budget.UserID), adminBudgetKey)
	r.cache.Bump(ctx, userReportVersion(budget.UserID), adminReportVersion)
	return nil
}

func (r *Budgets) GetByCategory(ctx context.Context, category string) (domain.Budget, error) {
	return r.next.GetByCategory(ctx, category)
}

func (r *Budgets) List(ctx context.Context) ([]domain.Budget, error) {
	actor, err := access.From(ctx)
	if err != nil {
		return nil, err
	}
	key := budgetKey(actor)
	if raw, ok := r.cache.Get(ctx, key); ok {
		var items []domain.Budget
		if err := json.Unmarshal([]byte(raw), &items); err == nil {
			return items, nil
		}
	}

	items, err := r.next.List(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return items, nil
	}
	r.cache.Set(ctx, key, string(raw), budgetsTTL)
	return items, nil
}

const adminBudgetKey = "budgets:{admin}"

func budgetKey(actor access.Actor) string {
	if actor.Admin {
		return adminBudgetKey
	}
	return userBudgetKey(actor.UserID)
}

func userBudgetKey(userID int64) string {
	return fmt.Sprintf("budgets:{user:%d}", userID)
}

func userReportVersion(userID int64) string {
	return fmt.Sprintf("report:{user:%d}:ver", userID)
}

const adminReportVersion = "report:{admin}:ver"
