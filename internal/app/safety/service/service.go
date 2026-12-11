package service

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type safetyService struct {
	safetyRepo contracts.SafetyRepository
	transactor database.Transactor
}

func NewSafetyService(safetyRepo contracts.SafetyRepository, transactor database.Transactor) contracts.SafetyService {
	return &safetyService{safetyRepo: safetyRepo, transactor: transactor}
}
