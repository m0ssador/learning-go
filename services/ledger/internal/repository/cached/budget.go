package cached

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/m0ssador/learning-go/functions/ledger/internal/access"
	"github.com/m0ssador/learning-go/functions/ledger/internal/cache"
	"github.com/m0ssador/learning-go/functions/ledger/internal/domain"
)

func budgetCacheKey(actor access.Actor) string {
	if actor.Admin {
		return "budgets:admin"
	}
	return fmt.Sprintf("budgets:user:%d", actor.UserID)
}

const budgetsTTL = 30 * time.Second

type Budgets struct {
	next domain.BudgetRepository
}

func NewBudgets(next domain.BudgetRepository) *Budgets {
	return &Budgets{next: next}
}

func (r *Budgets) Save(ctx context.Context, budget domain.Budget) error {
	if err := r.next.Save(ctx, budget); err != nil {
		return err
	}
	if err := cache.Del(ctx, fmt.Sprintf("budgets:user:%d", budget.UserID)); err != nil {
		return err
	}
	if err := cache.Del(ctx, "budgets:admin"); err != nil {
		return err
	}
	return cache.Del(ctx, "budgets:all")
}

func (r *Budgets) GetByCategory(ctx context.Context, category string) (domain.Budget, error) {
	return r.next.GetByCategory(ctx, category)
}

func (r *Budgets) List(ctx context.Context) ([]domain.Budget, error) {
	actor, err := access.From(ctx)
	if err != nil {
		return nil, err
	}
	key := budgetCacheKey(actor)
	if raw, ok, err := cache.Get(ctx, key); err != nil {
		return nil, err
	} else if ok {
		var items []domain.Budget
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			return nil, err
		}
		log.Printf("cache hit %s", key)
		return items, nil
	}

	log.Printf("cache miss %s", key)
	items, err := r.next.List(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	if err := cache.Set(ctx, key, string(raw), budgetsTTL); err != nil {
		return nil, err
	}
	return items, nil
}
