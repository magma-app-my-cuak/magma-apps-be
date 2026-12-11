package repository

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type locationRepository struct{ dbGetter database.DBGetter }

func NewLocationRepository(dbGetter database.DBGetter) contracts.LocationRepository {
	return &locationRepository{dbGetter: dbGetter}
}
