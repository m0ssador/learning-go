package pg

import (
	"context"
	"database/sql"
	"errors"

	"github.com/m0ssador/learning-go/functions/ledger/internal/access"
	"github.com/m0ssador/learning-go/functions/ledger/internal/domain"
)

type BudgetRepository struct {
	db *sql.DB
}

func NewBudgetRepository(db *sql.DB) *BudgetRepository {
	return &BudgetRepository{db: db}
}

func (r *BudgetRepository) Save(ctx context.Context, budget domain.Budget) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO budgets (user_id, category, limit_amount)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount
	`, budget.UserID, budget.Category, budget.Limit)
	return err
}

func (r *BudgetRepository) GetByCategory(ctx context.Context, category string) (domain.Budget, error) {
	actor, err := access.From(ctx)
	if err != nil {
		return domain.Budget{}, err
	}
	var budget domain.Budget
	err = r.db.QueryRowContext(ctx, `
		SELECT user_id, category, limit_amount
		FROM budgets
		WHERE user_id = $1 AND category = $2
	`, actor.UserID, category).Scan(&budget.UserID, &budget.Category, &budget.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Budget{}, err
	}
	return budget, nil
}

func (r *BudgetRepository) List(ctx context.Context) ([]domain.Budget, error) {
	actor, err := access.From(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT user_id, category, limit_amount
		FROM budgets
		WHERE $1::bool OR user_id = $2
		ORDER BY user_id, category
	`, actor.Admin, actor.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Budget, 0)
	for rows.Next() {
		var budget domain.Budget
		if err := rows.Scan(&budget.UserID, &budget.Category, &budget.Limit); err != nil {
			return nil, err
		}
		items = append(items, budget)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
