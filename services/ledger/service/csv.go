package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/m0ssador/learning-go/functions/ledger/internal/domain"
)

func (s *ledger) ImportCSV(ctx context.Context, content []byte, workers int) (ImportSummary, error) {
	rows, failures, err := parseTransactionsCSV(content)
	if err != nil {
		return ImportSummary{}, err
	}
	valid := make([]Transaction, 0, len(rows))
	indexes := make([]int, 0, len(rows))
	for _, row := range rows {
		valid = append(valid, row.tx)
		indexes = append(indexes, row.index)
	}
	summary, err := s.ImportTransactions(ctx, valid, workers)
	if err != nil {
		return summary, err
	}
	for i := range summary.Errors {
		summary.Errors[i].Index = indexes[summary.Errors[i].Index]
	}
	summary.Rejected += len(failures)
	summary.Errors = append(summary.Errors, failures...)
	sort.Slice(summary.Errors, func(i, j int) bool {
		return summary.Errors[i].Index < summary.Errors[j].Index
	})
	if summary.Errors == nil {
		summary.Errors = []ImportFailure{}
	}
	return summary, nil
}

func (s *ledger) ExportCSV(ctx context.Context, from, to time.Time) ([]byte, error) {
	items, err := s.ListTransactions(ctx)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"amount", "category", "description", "date", "user_id"}); err != nil {
		return nil, err
	}
	filter := !from.IsZero() || !to.IsZero()
	for _, tx := range items {
		if filter {
			date, err := time.Parse(time.DateOnly, tx.Date)
			if err != nil || date.Before(from) || date.After(to) {
				continue
			}
		}
		record := []string{
			strconv.FormatFloat(tx.Amount, 'f', -1, 64),
			tx.Category,
			tx.Description,
			tx.Date,
			strconv.FormatInt(tx.UserID, 10),
		}
		if err := w.Write(record); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type csvRow struct {
	index int
	tx    Transaction
}

func parseTransactionsCSV(content []byte) ([]csvRow, []ImportFailure, error) {
	content = bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(content)) == 0 {
		return nil, nil, nil
	}
	reader := csv.NewReader(bytes.NewReader(content))
	reader.Comma = detectComma(content)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil && err != io.EOF {
		return nil, nil, domain.Invalid("invalid csv")
	}

	start := 0
	columns := map[string]int{"amount": 0, "category": 1, "description": 2, "date": 3}
	if len(records) > 0 && isHeader(records[0]) {
		mapped, err := headerColumns(records[0])
		if err != nil {
			return nil, nil, err
		}
		columns = mapped
		start = 1
	}

	var rows []csvRow
	var failures []ImportFailure
	dataIndex := 0
	for _, record := range records[start:] {
		if recordIsEmpty(record) {
			continue
		}
		tx, err := transactionFromRecord(record, columns)
		if err != nil {
			failures = append(failures, ImportFailure{Index: dataIndex, Message: err.Error()})
			dataIndex++
			continue
		}
		rows = append(rows, csvRow{index: dataIndex, tx: tx})
		dataIndex++
	}
	return rows, failures, nil
}

func detectComma(content []byte) rune {
	line := content
	if i := bytes.IndexByte(content, '\n'); i >= 0 {
		line = content[:i]
	}
	if bytes.Count(line, []byte{';'}) > bytes.Count(line, []byte{','}) {
		return ';'
	}
	return ','
}

func isHeader(record []string) bool {
	for _, field := range record {
		if _, ok := csvColumn(field); ok {
			return true
		}
	}
	return false
}

func headerColumns(record []string) (map[string]int, error) {
	columns := map[string]int{}
	for i, field := range record {
		name, ok := csvColumn(field)
		if !ok {
			continue
		}
		columns[name] = i
	}
	for _, name := range []string{"amount", "category", "date"} {
		if _, ok := columns[name]; !ok {
			return nil, domain.Invalid("invalid csv")
		}
	}
	return columns, nil
}

func csvColumn(field string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "amount", "sum", "сумма":
		return "amount", true
	case "category", "категория":
		return "category", true
	case "description", "desc", "описание":
		return "description", true
	case "date", "дата":
		return "date", true
	default:
		return "", false
	}
}

func transactionFromRecord(record []string, columns map[string]int) (Transaction, error) {
	amountRaw, err := fieldAt(record, columns, "amount")
	if err != nil {
		return Transaction{}, err
	}
	amount, err := parseAmount(amountRaw)
	if err != nil {
		return Transaction{}, err
	}
	category, err := fieldAt(record, columns, "category")
	if err != nil {
		return Transaction{}, err
	}
	dateRaw, err := fieldAt(record, columns, "date")
	if err != nil {
		return Transaction{}, err
	}
	date, err := parseCSVDate(dateRaw)
	if err != nil {
		return Transaction{}, err
	}
	description, _ := fieldAt(record, columns, "description")
	return Transaction{
		Amount:      amount,
		Category:    strings.TrimSpace(category),
		Description: strings.TrimSpace(description),
		Date:        date,
	}, nil
}

func fieldAt(record []string, columns map[string]int, name string) (string, error) {
	i, ok := columns[name]
	if !ok {
		return "", nil
	}
	if i < 0 || i >= len(record) {
		return "", domain.Invalid("invalid csv row")
	}
	return record[i], nil
}

func recordIsEmpty(record []string) bool {
	for _, field := range record {
		if strings.TrimSpace(field) != "" {
			return false
		}
	}
	return true
}

func parseAmount(raw string) (float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "\u00a0", "")
	if s == "" {
		return 0, domain.Invalid("invalid amount")
	}
	if strings.Contains(s, ",") && strings.Contains(s, ".") {
		if strings.LastIndex(s, ",") > strings.LastIndex(s, ".") {
			s = strings.ReplaceAll(s, ".", "")
			s = strings.ReplaceAll(s, ",", ".")
		} else {
			s = strings.ReplaceAll(s, ",", "")
		}
	} else {
		s = strings.ReplaceAll(s, ",", ".")
	}
	amount, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, domain.Invalid("invalid amount")
	}
	return amount, nil
}

func parseCSVDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	layouts := []string{time.DateOnly, "02.01.2006", "02/01/2006", "02-01-2006"}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, s)
		if err == nil {
			return parsed.Format(time.DateOnly), nil
		}
	}
	return "", domain.Invalid("invalid date")
}
