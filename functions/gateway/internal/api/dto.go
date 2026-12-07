package api

import ledgerv1 "github.com/m0ssador/learning-go/functions/gateway/ledger/v1"

type CreateTransactionRequest struct {
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type TransactionResponse struct {
	ID          int     `json:"id"`
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
	Period   string  `json:"period"`
}

type BulkImportError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type BulkImportResponse struct {
	Accepted int               `json:"accepted"`
	Rejected int               `json:"rejected"`
	Errors   []BulkImportError `json:"errors"`
}

func (r CreateTransactionRequest) proto() *ledgerv1.CreateTransactionRequest {
	return &ledgerv1.CreateTransactionRequest{
		Amount:      r.Amount,
		Category:    r.Category,
		Description: r.Description,
		Date:        r.Date,
	}
}

func (r CreateBudgetRequest) proto() *ledgerv1.CreateBudgetRequest {
	return &ledgerv1.CreateBudgetRequest{
		Category: r.Category,
		Limit:    r.Limit,
	}
}

func transactionFromProto(tx *ledgerv1.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          int(tx.GetId()),
		Amount:      tx.GetAmount(),
		Category:    tx.GetCategory(),
		Description: tx.GetDescription(),
		Date:        tx.GetDate(),
	}
}

func budgetFromProto(budget *ledgerv1.Budget) BudgetResponse {
	return BudgetResponse{
		Category: budget.GetCategory(),
		Limit:    budget.GetLimit(),
		Period:   budget.GetPeriod(),
	}
}

func bulkFromProto(summary *ledgerv1.ImportTransactionsResponse) BulkImportResponse {
	errs := make([]BulkImportError, 0, len(summary.GetErrors()))
	for _, item := range summary.GetErrors() {
		errs = append(errs, BulkImportError{Index: int(item.GetIndex()), Error: item.GetError()})
	}
	return BulkImportResponse{
		Accepted: int(summary.GetAccepted()),
		Rejected: int(summary.GetRejected()),
		Errors:   errs,
	}
}
