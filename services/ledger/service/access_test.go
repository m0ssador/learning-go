package service_test

import (
	"context"
	"testing"

	"github.com/m0ssador/learning-go/services/ledger/internal/access"
	"github.com/m0ssador/learning-go/services/ledger/internal/domain"
	"github.com/m0ssador/learning-go/services/ledger/service"
)

func TestUserScopeAndAdmin(t *testing.T) {
	svc := service.New(&memBudgets{items: map[string]domain.Budget{}}, &memExpenses{}, nil)
	ada := access.NewContext(context.Background(), access.Actor{UserID: 1})
	bob := access.NewContext(context.Background(), access.Actor{UserID: 2})
	admin := access.NewContext(context.Background(), access.Actor{UserID: 9, Admin: true})

	if err := svc.SetBudget(ada, domain.Budget{Category: "еда", Limit: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddTransaction(ada, domain.Transaction{Amount: 40, Category: "еда", Date: "2025-09-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddTransaction(bob, domain.Transaction{Amount: 80, Category: "еда", Date: "2025-09-02"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddTransaction(ada, domain.Transaction{Amount: 70, Category: "еда", Date: "2025-09-03"}); err == nil {
		t.Fatal("ada budget was not applied")
	}

	adaRows, err := svc.ListTransactions(ada)
	if err != nil || len(adaRows) != 1 || adaRows[0].UserID != 1 {
		t.Fatalf("ada %+v err %v", adaRows, err)
	}
	bobRows, err := svc.ListTransactions(bob)
	if err != nil || len(bobRows) != 1 || bobRows[0].Amount != 80 {
		t.Fatalf("bob %+v err %v", bobRows, err)
	}
	all, err := svc.ListTransactions(admin)
	if err != nil || len(all) != 2 {
		t.Fatalf("admin %+v err %v", all, err)
	}

	adaBudgets, err := svc.ListBudgets(ada)
	if err != nil || len(adaBudgets) != 1 || adaBudgets[0].UserID != 1 {
		t.Fatalf("budgets %+v err %v", adaBudgets, err)
	}
	adminBudgets, err := svc.ListBudgets(admin)
	if err != nil || len(adminBudgets) != 1 {
		t.Fatalf("admin budgets %+v err %v", adminBudgets, err)
	}
}
