package repository

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type safetyRepository struct{ dbGetter database.DBGetter }

var _ contracts.SafetyRepository = (*safetyRepository)(nil)

func NewSafetyRepository(dbGetter database.DBGetter) contracts.SafetyRepository {
	return &safetyRepository{dbGetter: dbGetter}
}
