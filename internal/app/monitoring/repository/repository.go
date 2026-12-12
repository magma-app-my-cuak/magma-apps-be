package repository

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type monitoringRepository struct {
	dbGetter database.DBGetter
	demo     bool
}

var _ contracts.MonitoringRepository = (*monitoringRepository)(nil)

func NewMonitoringRepository(dbGetter database.DBGetter, demo bool) contracts.MonitoringRepository {
	return &monitoringRepository{dbGetter: dbGetter, demo: demo}
}
