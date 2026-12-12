package monitoring_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/internal/app/monitoring/service"
)

type snapshotRepository struct{ rows []entity.MonitoringRow }

func (r snapshotRepository) ListScopedRegions(context.Context, uuid.UUID) ([]dto.OperatorRegion, error) {
	return []dto.OperatorRegion{{ID: "demo-a", Level: "district"}}, nil
}
func (r snapshotRepository) ListVisibleMembers(context.Context, uuid.UUID, dto.MonitoringFilter, time.Time) ([]entity.MonitoringRow, error) {
	return r.rows, nil
}
func (r snapshotRepository) RecordDetailAccess(context.Context, uuid.UUID, uuid.UUID, dto.MonitoringFilter, bool) error {
	return nil
}

func TestSnapshotDeduplicatesMembersAndKeepsStaleSOS(t *testing.T) {
	firstFamily, secondFamily := uuid.New(), uuid.New()
	member := entity.MonitoringRow{UserID: uuid.New(), DistrictID: "demo-a", RecordedAt: time.Now().Add(-time.Hour), Safety: "unconfirmed"}
	sos := member
	sos.Safety = "sos"
	safe := entity.MonitoringRow{UserID: uuid.New(), DistrictID: "demo-a", RecordedAt: time.Now(), Safety: "safe"}
	member.FamilyID = firstFamily
	sos.FamilyID, sos.Complete = secondFamily, true
	safe.FamilyID = firstFamily
	monitoringService := service.NewMonitoringService(snapshotRepository{rows: []entity.MonitoringRow{member, sos, safe}}, nil)
	snapshot, _, err := monitoringService.GetMonitoringSnapshot(context.Background(), uuid.New(), dto.MonitoringFilter{DistrictID: "demo-a"})
	if err != nil {
		t.Fatal(err)
	}
	expected := dto.MonitoringCounts{Users: 2, Families: 2, Safe: 1, SOS: 1, Stale: 1}
	if snapshot.KPI != expected || *snapshot.Districts["demo-a"] != expected {
		t.Fatalf("unexpected KPIs: %+v, district %+v", snapshot.KPI, snapshot.Districts["demo-a"])
	}
	if snapshot.Families[0].Safety != "sos" || snapshot.Families[1].Safety != "unconfirmed" ||
		snapshot.Families[1].Complete || snapshot.Members[0].Freshness != "stale" {
		t.Fatalf("unexpected status: %+v %+v", snapshot.Families, snapshot.Members)
	}
}
