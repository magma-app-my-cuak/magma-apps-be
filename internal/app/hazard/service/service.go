package service

import "github.com/magma-apps/magma-apps-be/domain/contracts"

type hazardService struct {
	hazardRepo contracts.HazardRepository
	demo       bool
}

var _ contracts.HazardService = (*hazardService)(nil)

func NewHazardService(hazardRepo contracts.HazardRepository, demo bool) contracts.HazardService {
	return &hazardService{hazardRepo: hazardRepo, demo: demo}
}
