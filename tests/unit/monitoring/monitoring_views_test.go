package monitoring_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/monitoring/service"
)

func TestGetDashboardStripsItemsAndPropagatesErrors(t *testing.T) {
	repo := &monitoringRepoStub{
		regions: []dto.OperatorRegion{{ID: "dist-1", Level: "district"}},
	}
	hazards := &hazardServiceStub{
		feeds: []dto.HazardFeed{
			{Feed: "bmkg", Items: []dto.Hazard{{ID: "eq-1", Title: "Gempa"}}},
		},
	}
	svc := service.NewMonitoringService(repo, hazards)

	dash, err := svc.GetDashboard(t.Context(), uuid.New(), dto.MonitoringFilter{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(dash.Sources) != 1 || dash.Sources[0].Items != nil {
		t.Fatalf("expected stripped hazard items, got %+v", dash.Sources)
	}

	hazards.feedsErr = errors.New("hazard unavailable")
	if _, err := svc.GetDashboard(t.Context(), uuid.New(), dto.MonitoringFilter{}); !errors.Is(err, hazards.feedsErr) {
		t.Fatalf("expected hazard error, got %v", err)
	}
}

func TestListFamiliesPaginationAndCursorBounds(t *testing.T) {
	f1 := uuid.MustParse("00000000-0000-4000-8000-000000000001")
	f2 := uuid.MustParse("00000000-0000-4000-8000-000000000002")
	f3 := uuid.MustParse("00000000-0000-4000-8000-000000000003")
	now := time.Now().UTC()
	repo := &monitoringRepoStub{
		regions: []dto.OperatorRegion{{ID: "dist-1", Level: "district"}},
		rows: []entity.MonitoringRow{
			{FamilyID: f1, FamilyName: "One", Complete: true, UserID: uuid.New(), DistrictID: "dist-1", RecordedAt: now, Safety: "safe"},
			{FamilyID: f2, FamilyName: "Two", Complete: true, UserID: uuid.New(), DistrictID: "dist-1", RecordedAt: now, Safety: "safe"},
			{FamilyID: f3, FamilyName: "Three", Complete: true, UserID: uuid.New(), DistrictID: "dist-1", RecordedAt: now, Safety: "safe"},
		},
	}
	svc := service.NewMonitoringService(repo, nil)

	for _, limit := range []int{0, 101} {
		if _, err := svc.ListFamilies(t.Context(), uuid.New(), dto.MonitoringFilter{}, limit, ""); err == nil {
			t.Fatalf("expected limit error for %d", limit)
		}
	}

	page1, err := svc.ListFamilies(t.Context(), uuid.New(), dto.MonitoringFilter{}, 2, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(page1.Families) != 2 || page1.NextCursor == nil || *page1.NextCursor != f2.String() {
		t.Fatalf("unexpected page1: %+v", page1)
	}
	for i, fam := range page1.Families {
		if fam.Members != nil {
			t.Fatalf("expected nil Members on family[%d] in list view", i)
		}
	}

	page2, err := svc.ListFamilies(t.Context(), uuid.New(), dto.MonitoringFilter{}, 2, *page1.NextCursor)
	if err != nil {
		t.Fatalf("unexpected error on page2: %v", err)
	}
	if len(page2.Families) != 1 || page2.Families[0].ID != f3 || page2.NextCursor != nil {
		t.Fatalf("unexpected page2: %+v", page2)
	}

	pageEnd, err := svc.ListFamilies(t.Context(), uuid.New(), dto.MonitoringFilter{}, 2, f3.String())
	if err != nil {
		t.Fatalf("unexpected error on trailing cursor: %v", err)
	}
	if pageEnd.Families == nil || len(pageEnd.Families) != 0 || pageEnd.NextCursor != nil {
		t.Fatalf("expected empty non-nil families on trailing cursor, got %+v", pageEnd)
	}

	var invalid errx.Invalid
	if _, err := svc.ListFamilies(t.Context(), uuid.New(), dto.MonitoringFilter{}, 2, uuid.NewString()); !errors.As(err, &invalid) {
		t.Fatalf("expected errx.Invalid for unknown cursor, got %v", err)
	}
}

func TestGetFamilyDetailAuditsAccessAndHandlesMissing(t *testing.T) {
	famID := uuid.New()
	opID := uuid.New()
	now := time.Now().UTC()
	repo := &monitoringRepoStub{
		regions: []dto.OperatorRegion{{ID: "dist-1", Level: "district"}},
		rows: []entity.MonitoringRow{
			{FamilyID: famID, FamilyName: "Keluarga A", Complete: true, UserID: uuid.New(), DistrictID: "dist-1", RecordedAt: now, Safety: "safe"},
		},
	}
	svc := service.NewMonitoringService(repo, nil)

	fam, err := svc.GetFamilyDetail(t.Context(), opID, famID, dto.MonitoringFilter{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fam.ID != famID || len(fam.Members) != 1 || len(repo.auditCalls) != 1 || !repo.auditCalls[0].allowed {
		t.Fatalf("unexpected detail/audit result: fam=%+v audit=%+v", fam, repo.auditCalls)
	}

	missingID := uuid.New()
	if _, err := svc.GetFamilyDetail(t.Context(), opID, missingID, dto.MonitoringFilter{}); !errors.Is(err, errx.NotFound) {
		t.Fatalf("expected errx.NotFound, got %v", err)
	}
	if len(repo.auditCalls) != 2 || repo.auditCalls[1].allowed || repo.auditCalls[1].familyID != missingID {
		t.Fatalf("expected denied audit record, got %+v", repo.auditCalls)
	}

	repo.recordErr = errors.New("audit insert failed")
	if _, err := svc.GetFamilyDetail(t.Context(), opID, missingID, dto.MonitoringFilter{}); !errors.Is(err, repo.recordErr) {
		t.Fatalf("expected audit error to propagate, got %v", err)
	}
}

func TestGetMapZoomBBoxAndHazardFiltering(t *testing.T) {
	now := time.Now().UTC()
	insideUser := uuid.New()
	outsideUser := uuid.New()
	repo := &monitoringRepoStub{
		regions: []dto.OperatorRegion{{ID: "dist-1", Level: "district"}},
		rows: []entity.MonitoringRow{
			{FamilyID: uuid.New(), UserID: insideUser, DistrictID: "dist-1", Lat: -6.2, Lng: 106.8, RecordedAt: now, Safety: "safe"},
			{FamilyID: uuid.New(), UserID: outsideUser, DistrictID: "dist-1", Lat: -7.5, Lng: 110.4, RecordedAt: now, Safety: "safe"},
		},
	}
	hazards := &hazardServiceStub{
		feeds: []dto.HazardFeed{
			{
				Feed: "magma",
				Items: []dto.Hazard{
					{ID: "in", Lat: floatPtr(-6.3), Lng: floatPtr(106.9)},
					{ID: "out", Lat: floatPtr(-8.0), Lng: floatPtr(112.0)},
					{ID: "nil-coords", Lat: nil, Lng: nil},
				},
			},
		},
	}
	svc := service.NewMonitoringService(repo, hazards)
	bbox := dto.MonitoringBounds{106.0, -7.0, 107.5, -6.0}

	for _, zoom := range []int{-1, 25} {
		var invalid errx.Invalid
		if _, err := svc.GetMap(t.Context(), uuid.New(), dto.MonitoringFilter{}, bbox, zoom); !errors.As(err, &invalid) {
			t.Fatalf("expected zoom validation error for %d, got %v", zoom, err)
		}
	}

	lowZoom, err := svc.GetMap(t.Context(), uuid.New(), dto.MonitoringFilter{}, bbox, 11)
	if err != nil {
		t.Fatalf("unexpected error at zoom 11: %v", err)
	}
	if lowZoom.VisibleByDistrict["dist-1"] != 1 || len(lowZoom.Members.Features) != 0 {
		t.Fatalf("expected 1 visible and 0 point features at zoom 11, got %+v", lowZoom)
	}

	highZoom, err := svc.GetMap(t.Context(), uuid.New(), dto.MonitoringFilter{}, bbox, 12)
	if err != nil {
		t.Fatalf("unexpected error at zoom 12: %v", err)
	}
	if len(highZoom.Members.Features) != 1 || highZoom.Members.Features[0].Properties.UserID != insideUser ||
		highZoom.Members.Features[0].Geometry.Coordinates != [2]float64{106.8, -6.2} {
		t.Fatalf("unexpected GeoJSON features at zoom 12: %+v", highZoom.Members.Features)
	}
	if len(highZoom.HazardFeeds) != 1 || len(highZoom.HazardFeeds[0].Items) != 2 ||
		highZoom.HazardFeeds[0].Items[0].ID != "in" || highZoom.HazardFeeds[0].Items[1].ID != "nil-coords" {
		t.Fatalf("unexpected hazard filtering: %+v", highZoom.HazardFeeds)
	}
}
