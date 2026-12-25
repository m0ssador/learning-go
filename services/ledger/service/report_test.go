package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/m0ssador/learning-go/services/ledger/internal/domain"
	"github.com/m0ssador/learning-go/services/ledger/service"
)

type sumExpenses struct {
	memExpenses
	categories []string
	sums       map[string]float64
}

func (m *sumExpenses) Categories(context.Context, time.Time, time.Time) ([]domain.SpendKey, error) {
	keys := make([]domain.SpendKey, 0, len(m.categories))
	for _, category := range m.categories {
		keys = append(keys, domain.SpendKey{UserID: 1, Category: category})
	}
	return keys, nil
}

func (m *sumExpenses) SumBetween(_ context.Context, userID int64, category string, _, _ time.Time) (float64, error) {
	if userID != 1 {
		return 0, nil
	}
	return m.sums[category], nil
}

func TestReportSummaryPercentAndTotal(t *testing.T) {
	budgets := &memBudgets{items: map[string]domain.Budget{}}
	if err := budgets.Save(context.Background(), domain.Budget{UserID: 1, Category: "еда", Limit: 5000, Period: "month"}); err != nil {
		t.Fatal(err)
	}
	if err := budgets.Save(context.Background(), domain.Budget{UserID: 1, Category: "жильё", Limit: 20000, Period: "month"}); err != nil {
		t.Fatal(err)
	}
	svc := service.New(budgets, &sumExpenses{
		categories: []string{"транспорт", "еда"},
		sums:       map[string]float64{"еда": 450, "транспорт": 129, "прочее": 1},
	}, nil)

	report, err := svc.ReportSummary(userCtx(), time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 579 {
		t.Fatalf("total %v", report.Total)
	}
	if len(report.Categories) != 3 {
		t.Fatalf("categories %+v", report.Categories)
	}
	want := []struct {
		category string
		total    float64
		limit    float64
		percent  *float64
	}{
		{category: "еда", total: 450, limit: 5000, percent: floatPtr(9)},
		{category: "жильё", total: 0, limit: 20000, percent: floatPtr(0)},
		{category: "транспорт", total: 129},
	}
	for i, item := range want {
		got := report.Categories[i]
		if got.Category != item.category || got.Total != item.total || got.Limit != item.limit {
			t.Fatalf("row %d %+v", i, got)
		}
		if (got.Percent == nil) != (item.percent == nil) || (got.Percent != nil && *got.Percent != *item.percent) {
			t.Fatalf("percent %d %+v", i, got)
		}
	}
}

func TestReportSummaryRoundsPercent(t *testing.T) {
	budgets := &memBudgets{items: map[string]domain.Budget{}}
	if err := budgets.Save(context.Background(), domain.Budget{UserID: 1, Category: "еда", Limit: 3, Period: "month"}); err != nil {
		t.Fatal(err)
	}
	svc := service.New(budgets, &sumExpenses{
		categories: []string{"еда"},
		sums:       map[string]float64{"еда": 1},
	}, nil)
	report, err := svc.ReportSummary(userCtx(), time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Categories) != 1 || report.Categories[0].Percent == nil || *report.Categories[0].Percent != 33.33 || report.Total != 1 {
		t.Fatalf("%+v", report)
	}
}

func TestReportSummaryEmpty(t *testing.T) {
	svc := service.New(&memBudgets{items: map[string]domain.Budget{}}, &sumExpenses{}, nil)
	report, err := svc.ReportSummary(userCtx(), time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 0 || len(report.Categories) != 0 {
		t.Fatalf("%+v", report)
	}
}

func floatPtr(v float64) *float64 {
	return &v
}
