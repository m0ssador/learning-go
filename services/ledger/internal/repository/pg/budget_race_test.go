package pg_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/m0ssador/learning-go/services/ledger/internal/access"
	"github.com/m0ssador/learning-go/services/ledger/internal/domain"
	"github.com/m0ssador/learning-go/services/ledger/internal/repository/pg"
)

func TestConcurrentAddsRespectBudget(t *testing.T) {
	ctx := context.Background()
	container, err := postgres.Run(ctx, "postgres:18-alpine",
		postgres.WithDatabase("cashapp"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Skipf("postgres container: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := applyLedgerSchema(db); err != nil {
		t.Fatal(err)
	}

	budgets := pg.NewBudgetRepository(db)
	user := access.NewContext(ctx, access.Actor{UserID: 1})
	if err := budgets.Save(user, domain.Budget{UserID: 1, Category: "еда", Limit: 100}); err != nil {
		t.Fatal(err)
	}

	var okCount atomic.Int64
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			expenses := pg.NewExpenseRepository(db)
			_, err := expenses.Add(user, domain.Transaction{
				UserID: 1, Amount: 60, Category: "еда", Date: "2025-09-10",
			})
			if err == nil {
				okCount.Add(1)
				return
			}
			if err != domain.ErrBudgetExceeded {
				t.Errorf("add: %v", err)
			}
		}()
	}
	wg.Wait()

	if okCount.Load() != 1 {
		t.Fatalf("accepted %d, want 1", okCount.Load())
	}
	var spent float64
	if err := db.QueryRow(`SELECT COALESCE(SUM(amount), 0) FROM expenses`).Scan(&spent); err != nil {
		t.Fatal(err)
	}
	if spent != 60 {
		t.Fatalf("spent %v, want 60", spent)
	}
}

func applyLedgerSchema(db *sql.DB) error {
	for _, name := range []string{"00001_create_budgets_and_expenses.sql", "00002_owner.sql"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "migrations", name))
		if err != nil {
			return err
		}
		up := string(raw)
		if i := strings.Index(up, "-- +goose Down"); i >= 0 {
			up = up[:i]
		}
		up = strings.ReplaceAll(up, "-- +goose Up", "")
		up = strings.ReplaceAll(up, "-- +goose StatementBegin", "")
		up = strings.ReplaceAll(up, "-- +goose StatementEnd", "")
		if _, err := db.Exec(up); err != nil {
			return err
		}
	}
	return nil
}
