package service_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/m0ssador/learning-go/functions/ledger/internal/domain"
	"github.com/m0ssador/learning-go/functions/ledger/service"
)

func TestImportCSVBankExport(t *testing.T) {
	svc := service.New(&memBudgets{items: map[string]domain.Budget{
		"еда": {Category: "еда", Limit: 1000},
	}}, &memExpenses{})

	body := []byte("дата;сумма;категория;описание\n10.09.2025;450,50;еда;ланч\n11.09.2025;нет;еда;мусор\n12.09.2025;2000;еда;сверх\n")
	summary, err := svc.ImportCSV(context.Background(), body, 2)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Accepted != 1 || summary.Rejected != 2 {
		t.Fatalf("summary %+v", summary)
	}
	if summary.Errors[0].Index != 1 || summary.Errors[0].Message != "invalid amount" {
		t.Fatalf("parse error %+v", summary.Errors[0])
	}
	if summary.Errors[1].Index != 2 || summary.Errors[1].Message != "budget exceeded" {
		t.Fatalf("budget error %+v", summary.Errors[1])
	}

	saved, err := svc.ListTransactions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].Amount != 450.5 || saved[0].Date != "2025-09-10" {
		t.Fatalf("saved %+v", saved)
	}
}

func TestImportCSVWithoutHeader(t *testing.T) {
	svc := service.New(&memBudgets{items: map[string]domain.Budget{}}, &memExpenses{})
	body := []byte("89,транспорт,метро,2025-09-12\n")
	summary, err := svc.ImportCSV(context.Background(), body, 1)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Accepted != 1 || summary.Rejected != 0 {
		t.Fatalf("summary %+v", summary)
	}
}

func TestImportCSVInvalidFile(t *testing.T) {
	svc := service.New(&memBudgets{items: map[string]domain.Budget{}}, &memExpenses{})
	_, err := svc.ImportCSV(context.Background(), []byte("только дата,описание\n"), 1)
	var invalid *domain.ValidationError
	if !asValidation(err, &invalid) || invalid.Error() != "invalid csv" {
		t.Fatalf("err %v", err)
	}
}

func TestExportCSVFiltersPeriod(t *testing.T) {
	svc := service.New(&memBudgets{items: map[string]domain.Budget{}}, &memExpenses{})
	for _, tx := range []service.Transaction{
		{Amount: 10, Category: "еда", Description: "хлеб", Date: "2025-09-01"},
		{Amount: 20, Category: "транспорт", Description: "метро", Date: "2025-10-01"},
	} {
		if _, err := svc.AddTransaction(context.Background(), tx); err != nil {
			t.Fatal(err)
		}
	}
	from := time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC)
	content, err := svc.ExportCSV(context.Background(), from, to)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(content, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("missing BOM")
	}
	text := string(content[3:])
	if !strings.Contains(text, "amount,category,description,date") || !strings.Contains(text, "еда") || strings.Contains(text, "метро") {
		t.Fatalf("csv %s", text)
	}
}

func asValidation(err error, target **domain.ValidationError) bool {
	v, ok := err.(*domain.ValidationError)
	if ok {
		*target = v
	}
	return ok
}
