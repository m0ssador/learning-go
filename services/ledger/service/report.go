package service

import (
	"context"
	"log"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/m0ssador/learning-go/functions/ledger/internal/access"
	"github.com/m0ssador/learning-go/functions/ledger/internal/domain"
)

type CategoryReport struct {
	UserID   int64
	Category string
	Total    float64
	Limit    float64
	Percent  *float64
}

type PeriodReport struct {
	Categories []CategoryReport
	Total      float64
}

const reportHeartbeat = 400 * time.Millisecond

type categorySum struct {
	userID   int64
	category string
	total    float64
	err      error
}

func (s *ledger) ReportSummary(ctx context.Context, from, to time.Time) (PeriodReport, error) {
	if _, err := access.From(ctx); err != nil {
		return PeriodReport{}, err
	}
	stop := startReportHeartbeat(ctx)
	defer stop()

	categories, err := s.expenses.Categories(ctx, from, to)
	if err != nil {
		return PeriodReport{}, err
	}

	totals := make([]categorySum, len(categories))
	var wg sync.WaitGroup
	for i, key := range categories {
		wg.Add(1)
		go func(i int, key domain.SpendKey) {
			defer wg.Done()
			if err := ctx.Err(); err != nil {
				totals[i] = categorySum{err: err}
				return
			}
			total, err := s.expenses.SumBetween(ctx, key.UserID, key.Category, from, to)
			totals[i] = categorySum{userID: key.UserID, category: key.Category, total: total, err: err}
		}(i, key)
	}
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return PeriodReport{}, err
	}
	type ownerCategory struct {
		userID   int64
		category string
	}
	spent := make(map[ownerCategory]float64, len(totals))
	for _, item := range totals {
		if item.err != nil {
			return PeriodReport{}, item.err
		}
		spent[ownerCategory{item.userID, item.category}] = item.total
	}

	budgets, err := s.budgets.List(ctx)
	if err != nil {
		return PeriodReport{}, err
	}
	limits := make(map[ownerCategory]float64, len(budgets))
	for _, budget := range budgets {
		if budget.Limit > 0 {
			limits[ownerCategory{budget.UserID, budget.Category}] = budget.Limit
		}
	}

	names := make(map[ownerCategory]struct{}, len(spent)+len(limits))
	for key := range spent {
		names[key] = struct{}{}
	}
	for key := range limits {
		names[key] = struct{}{}
	}
	ordered := make([]ownerCategory, 0, len(names))
	for key := range names {
		ordered = append(ordered, key)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].userID != ordered[j].userID {
			return ordered[i].userID < ordered[j].userID
		}
		return ordered[i].category < ordered[j].category
	})

	rows := make([]CategoryReport, 0, len(ordered))
	var grand float64
	for _, key := range ordered {
		total := spent[key]
		grand += total
		row := CategoryReport{UserID: key.userID, Category: key.category, Total: total}
		if limit, ok := limits[key]; ok {
			row.Limit = limit
			row.Percent = budgetPercent(total, limit)
		}
		rows = append(rows, row)
	}
	return PeriodReport{Categories: rows, Total: grand}, nil
}

func budgetPercent(spent, limit float64) *float64 {
	percent := math.Round(spent/limit*10000) / 100
	return &percent
}

func startReportHeartbeat(ctx context.Context) func() {
	ticker := time.NewTicker(reportHeartbeat)
	done := make(chan struct{})
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				log.Printf("идёт расчёт отчёта")
			case <-ctx.Done():
				log.Printf("расчёт отчёта остановлен: %v", ctx.Err())
				return
			case <-done:
				if err := ctx.Err(); err != nil {
					log.Printf("расчёт отчёта остановлен: %v", err)
					return
				}
				log.Printf("расчёт отчёта завершён")
				return
			}
		}
	}()
	return func() { close(done) }
}
