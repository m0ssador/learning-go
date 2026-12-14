package cached

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/m0ssador/learning-go/services/ledger/internal/access"
	"github.com/m0ssador/learning-go/services/ledger/internal/cache"
	"github.com/m0ssador/learning-go/services/ledger/internal/domain"
)

const (
	budgetsKey = "budgets:all"
	budgetsTTL = 30 * time.Second
)

type storedBudgets struct {
	UserID int64           `json:"user_id"`
	Admin  bool            `json:"admin"`
	Items  []domain.Budget `json:"items"`
}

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
	if err := cache.Del(ctx, budgetsKey); err != nil {
		return err
	}
	return cache.DelByPrefix(ctx, "report:summary:")
}

func (r *Budgets) GetByCategory(ctx context.Context, category string) (domain.Budget, error) {
	return r.next.GetByCategory(ctx, category)
}

func (r *Budgets) List(ctx context.Context) ([]domain.Budget, error) {
	actor, err := access.From(ctx)
	if err != nil {
		return nil, err
	}
	if raw, ok, err := cache.Get(ctx, budgetsKey); err != nil {
		return nil, err
	} else if ok {
		var stored storedBudgets
		if err := json.Unmarshal([]byte(raw), &stored); err == nil && stored.UserID == actor.UserID && stored.Admin == actor.Admin {
			log.Printf("cache hit %s", budgetsKey)
			return stored.Items, nil
		}
	}

	log.Printf("cache miss %s", budgetsKey)
	items, err := r.next.List(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(storedBudgets{UserID: actor.UserID, Admin: actor.Admin, Items: items})
	if err != nil {
		return nil, err
	}
	if err := cache.Set(ctx, budgetsKey, string(raw), budgetsTTL); err != nil {
		return nil, err
	}
	return items, nil
}
