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

type familyService struct {
	familyRepo contracts.FamilyRepository
	tx         TxRunner
}

var _ contracts.FamilyService = (*familyService)(nil)

func NewFamilyService(familyRepo contracts.FamilyRepository) contracts.FamilyService {
	return NewFamilyServiceWithTransactor(familyRepo, nil)
}

func NewFamilyServiceWithTransactor(familyRepo contracts.FamilyRepository, tx TxRunner) contracts.FamilyService {
	if tx == nil {
		tx = noopTransactor{}
	} else if dbTx, ok := tx.(database.Transactor); ok && dbTx == (database.Transactor{}) {
		tx = noopTransactor{}
	}
	return &familyService{
		familyRepo: familyRepo,
		tx:         tx,
	}
}
