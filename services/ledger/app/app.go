package app

import (
	"context"
	"database/sql"
	"errors"
	"log"

	"github.com/m0ssador/learning-go/services/ledger/internal/cache"
	"github.com/m0ssador/learning-go/services/ledger/internal/db"
	"github.com/m0ssador/learning-go/services/ledger/internal/repository/cached"
	"github.com/m0ssador/learning-go/services/ledger/internal/repository/pg"
	"github.com/m0ssador/learning-go/services/ledger/service"
)

type Handle struct {
	Service service.Service
	db      *sql.DB
	cache   *cache.Store
}

func New(ctx context.Context) (*Handle, error) {
	opened, err := db.Open(ctx)
	if err != nil {
		return nil, err
	}
	store := cache.Open(ctx)

	budgets := cached.NewBudgets(pg.NewBudgetRepository(opened), store)
	expenses := cached.NewExpenses(pg.NewExpenseRepository(opened), store)
	log.Printf("подключение к PostgreSQL установлено")
	return &Handle{
		Service: service.New(budgets, expenses, store),
		db:      opened,
		cache:   store,
	}, nil
}

func (h *Handle) Close() error {
	if h == nil {
		return nil
	}
	return errors.Join(h.cache.Close(), h.db.Close())
}

func (h *Handle) Reset(ctx context.Context) {
	if h == nil || h.db == nil {
		return
	}
	if _, err := h.db.ExecContext(ctx, `TRUNCATE TABLE expenses, budgets RESTART IDENTITY`); err != nil {
		log.Printf("reset database: %v", err)
	}
	cached.Clear(ctx, h.cache)
}
