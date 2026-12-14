package service

import (
	"context"
	"log"
	"math"
	"sort"
	"sync"
	"time"
)

type CategoryReport struct {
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
	category string
	total    float64
	err      error
}

func (s *ledger) ReportSummary(ctx context.Context, from, to time.Time) (PeriodReport, error) {
	stop := startReportHeartbeat(ctx)
	defer stop()

	categories, err := s.expenses.Categories(ctx, from, to)
	if err != nil {
		return PeriodReport{}, err
	}

	totals := make([]categorySum, len(categories))
	var wg sync.WaitGroup
	for i, category := range categories {
		wg.Add(1)
		go func(i int, category string) {
			defer wg.Done()
			if err := ctx.Err(); err != nil {
				totals[i] = categorySum{err: err}
				return
			}
			total, err := s.expenses.SumBetween(ctx, category, from, to)
			totals[i] = categorySum{category: category, total: total, err: err}
		}(i, category)
	}
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return PeriodReport{}, err
	}
	spent := make(map[string]float64, len(totals))
	for _, item := range totals {
		if item.err != nil {
			return PeriodReport{}, item.err
		}
		spent[item.category] = item.total
	}

	budgets, err := s.budgets.List(ctx)
	if err != nil {
		return PeriodReport{}, err
	}
	limits := make(map[string]float64, len(budgets))
	for _, budget := range budgets {
		if budget.Limit > 0 {
			limits[budget.Category] = budget.Limit
		}
	}

	names := make(map[string]struct{}, len(spent)+len(limits))
	for category := range spent {
		names[category] = struct{}{}
	}
	for category := range limits {
		names[category] = struct{}{}
	}
	ordered := make([]string, 0, len(names))
	for category := range names {
		ordered = append(ordered, category)
	}
	sort.Strings(ordered)

	rows := make([]CategoryReport, 0, len(ordered))
	var grand float64
	for _, category := range ordered {
		total := spent[category]
		grand += total
		row := CategoryReport{Category: category, Total: total}
		if limit, ok := limits[category]; ok {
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
