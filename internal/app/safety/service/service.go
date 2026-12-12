package service

import (
	"context"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type TxRunner interface {
	WithinTransaction(context.Context, func(context.Context) error) error
}

type noopTransactor struct{}

func (noopTransactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type safetyService struct {
	safetyRepo contracts.SafetyRepository
	transactor TxRunner
}

var _ contracts.SafetyService = (*safetyService)(nil)

func NewSafetyService(safetyRepo contracts.SafetyRepository, transactor database.Transactor) contracts.SafetyService {
	return NewSafetyServiceWithTransactor(safetyRepo, transactor)
}

func NewSafetyServiceWithTransactor(safetyRepo contracts.SafetyRepository, tx TxRunner) contracts.SafetyService {
	if tx == nil {
		tx = noopTransactor{}
	} else if dbTx, ok := tx.(database.Transactor); ok && dbTx == (database.Transactor{}) {
		tx = noopTransactor{}
	}
	return &safetyService{safetyRepo: safetyRepo, transactor: tx}
}
