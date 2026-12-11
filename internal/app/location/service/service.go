package service

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type locationService struct {
	locationRepo contracts.LocationRepository
	transactor   database.Transactor
}

func NewLocationService(locationRepo contracts.LocationRepository, transactor database.Transactor) contracts.LocationService {
	return &locationService{locationRepo: locationRepo, transactor: transactor}
}
