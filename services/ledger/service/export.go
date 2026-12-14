package service

import (
	"github.com/m0ssador/learning-go/services/ledger/internal/access"
	"github.com/m0ssador/learning-go/services/ledger/internal/domain"
)

type (
	Budget          = domain.Budget
	Transaction     = domain.Transaction
	SummaryItem     = domain.SummaryItem
	ValidationError = domain.ValidationError
)

var (
	ErrBudgetExceeded  = domain.ErrBudgetExceeded
	ErrUnauthenticated = access.ErrUnauthenticated
)
