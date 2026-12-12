package repository

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type hazardRepository struct{ dbGetter database.DBGetter }

var _ contracts.HazardRepository = (*hazardRepository)(nil)

func NewHazardRepository(dbGetter database.DBGetter) contracts.HazardRepository {
	return &hazardRepository{dbGetter: dbGetter}
}
