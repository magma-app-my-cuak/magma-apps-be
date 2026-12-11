package repository

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type identityRepository struct {
	dbGetter database.DBGetter
}

func NewIdentityRepository(dbGetter database.DBGetter) contracts.IdentityRepository {
	return &identityRepository{dbGetter: dbGetter}
}
