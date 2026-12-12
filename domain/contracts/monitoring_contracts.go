package contracts

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
)

type MonitoringRepository interface {
	ListScopedRegions(context.Context, uuid.UUID) ([]dto.OperatorRegion, error)
	ListVisibleMembers(context.Context, uuid.UUID, dto.MonitoringFilter, time.Time) ([]entity.MonitoringRow, error)
	RecordDetailAccess(context.Context, uuid.UUID, uuid.UUID, dto.MonitoringFilter, bool) error
}

type MonitoringService interface {
	GetMonitoringSnapshot(context.Context, uuid.UUID, dto.MonitoringFilter) (dto.MonitoringSnapshot, []dto.OperatorRegion, error)
	GetDashboard(context.Context, uuid.UUID, dto.MonitoringFilter) (dto.MonitoringDashboard, error)
	GetMap(context.Context, uuid.UUID, dto.MonitoringFilter, dto.MonitoringBounds, int) (dto.MonitoringMap, error)
	ListFamilies(context.Context, uuid.UUID, dto.MonitoringFilter, int, string) (dto.MonitoringFamilyPage, error)
	GetFamilyDetail(context.Context, uuid.UUID, uuid.UUID, dto.MonitoringFilter) (dto.MonitoringFamily, error)
}
