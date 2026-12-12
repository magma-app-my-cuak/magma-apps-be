package repository

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type familyRepository struct{ dbGetter database.DBGetter }

var _ contracts.FamilyRepository = (*familyRepository)(nil)

func NewFamilyRepository(dbGetter database.DBGetter) contracts.FamilyRepository {
	return &familyRepository{dbGetter: dbGetter}
}
