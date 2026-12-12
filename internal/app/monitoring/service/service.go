package service

import "github.com/magma-apps/magma-apps-be/domain/contracts"

type monitoringService struct {
	monitoringRepo contracts.MonitoringRepository
	hazardService  contracts.HazardService
}

var _ contracts.MonitoringService = (*monitoringService)(nil)

func NewMonitoringService(monitoringRepo contracts.MonitoringRepository, hazardService contracts.HazardService) contracts.MonitoringService {
	return &monitoringService{monitoringRepo: monitoringRepo, hazardService: hazardService}
}
