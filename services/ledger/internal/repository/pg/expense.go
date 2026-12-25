package pg

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/m0ssador/learning-go/services/ledger/internal/access"
	"github.com/m0ssador/learning-go/services/ledger/internal/domain"
)

type ExpenseRepository struct {
	db *sql.DB
}

func NewExpenseRepository(db *sql.DB) *ExpenseRepository {
	return &ExpenseRepository{db: db}
}

func (r *ExpenseRepository) Add(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	spentOn, err := time.Parse(time.DateOnly, tx.Date)
	if err != nil {
		return domain.Transaction{}, errors.New("transaction date must be YYYY-MM-DD")
	}

	dbtx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Transaction{}, err
	}
	defer func() { _ = dbtx.Rollback() }()

	var limit float64
	err = dbtx.QueryRowContext(ctx, `
		SELECT limit_amount
		FROM budgets
		WHERE user_id = $1 AND category = $2
		FOR UPDATE
	`, tx.UserID, tx.Category).Scan(&limit)
	switch {
	case err == nil:
		var spent float64
		if err := dbtx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(amount), 0)
			FROM expenses
			WHERE user_id = $1 AND category = $2
		`, tx.UserID, tx.Category).Scan(&spent); err != nil {
			return domain.Transaction{}, err
		}
		if spent+tx.Amount > limit {
			return domain.Transaction{}, domain.ErrBudgetExceeded
		}
	case errors.Is(err, sql.ErrNoRows):
	default:
		return domain.Transaction{}, err
	}

	err = dbtx.QueryRowContext(ctx, `
		INSERT INTO expenses (user_id, amount, category, description, date)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, tx.UserID, tx.Amount, tx.Category, tx.Description, spentOn).Scan(&tx.ID)
	if err != nil {
		return domain.Transaction{}, err
	}
	if err := dbtx.Commit(); err != nil {
		return domain.Transaction{}, err
	}
	return tx, nil
}

func (r *ExpenseRepository) List(ctx context.Context) ([]domain.Transaction, error) {
	actor, err := access.From(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, amount, category, COALESCE(description, ''), date
		FROM expenses
		WHERE $1::bool OR user_id = $2
		ORDER BY date DESC, id DESC
	`, actor.Admin, actor.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Transaction, 0)
	for rows.Next() {
		var tx domain.Transaction
		var spentOn time.Time
		if err := rows.Scan(&tx.ID, &tx.UserID, &tx.Amount, &tx.Category, &tx.Description, &spentOn); err != nil {
			return nil, err
		}
		tx.Date = spentOn.Format(time.DateOnly)
		items = append(items, tx)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *ExpenseRepository) SumByCategory(ctx context.Context, category string) (float64, error) {
	actor, err := access.From(ctx)
	if err != nil {
		return 0, err
	}
	var spent float64
	err = r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE user_id = $1 AND category = $2
	`, actor.UserID, category).Scan(&spent)
	if err != nil {
		return 0, err
	}
	return spent, nil
}

func (r *ExpenseRepository) Categories(ctx context.Context, from, to time.Time) ([]domain.SpendKey, error) {
	actor, err := access.From(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT user_id, category
		FROM expenses
		WHERE date >= $1 AND date <= $2 AND ($3::bool OR user_id = $4)
		ORDER BY user_id, category
	`, from, to, actor.Admin, actor.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categories := make([]domain.SpendKey, 0)
	for rows.Next() {
		var key domain.SpendKey
		if err := rows.Scan(&key.UserID, &key.Category); err != nil {
			return nil, err
		}
		categories = append(categories, key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return categories, nil
}

func (r *ExpenseRepository) SumBetween(ctx context.Context, userID int64, category string, from, to time.Time) (float64, error) {
	var total float64
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE user_id = $1 AND category = $2 AND date >= $3 AND date <= $4
	`, userID, category, from, to).Scan(&total)
	if err != nil {
		return 0, err
	}
	return total, nil
}

func (r *ExpenseRepository) Summary(ctx context.Context, from, to time.Time) ([]domain.SummaryItem, error) {
	actor, err := access.From(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT category, COALESCE(SUM(amount), 0)
		FROM expenses
		WHERE date >= $1 AND date <= $2 AND ($3::bool OR user_id = $4)
		GROUP BY category
		ORDER BY category
	`, from, to, actor.Admin, actor.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.SummaryItem, 0)
	for rows.Next() {
		var item domain.SummaryItem
		if err := rows.Scan(&item.Category, &item.Total); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
