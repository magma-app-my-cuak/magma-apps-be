package monitoring_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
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

type auditRecord struct {
	operatorID uuid.UUID
	familyID   uuid.UUID
	filter     dto.MonitoringFilter
	allowed    bool
}

type monitoringRepoStub struct {
	regions      []dto.OperatorRegion
	regionsErr   error
	rows         []entity.MonitoringRow
	rowsErr      error
	recordErr    error
	scopedCalls  int
	visibleCalls int
	lastFilter   dto.MonitoringFilter
	lastAsOf     time.Time
	auditCalls   []auditRecord
}

var _ contracts.MonitoringRepository = (*monitoringRepoStub)(nil)

func (r *monitoringRepoStub) ListScopedRegions(context.Context, uuid.UUID) ([]dto.OperatorRegion, error) {
	r.scopedCalls++
	if r.regionsErr != nil {
		return nil, r.regionsErr
	}
	return r.regions, nil
}

func (r *monitoringRepoStub) ListVisibleMembers(_ context.Context, _ uuid.UUID, filter dto.MonitoringFilter, asOf time.Time) ([]entity.MonitoringRow, error) {
	r.visibleCalls++
	r.lastFilter = filter
	r.lastAsOf = asOf
	if r.rowsErr != nil {
		return nil, r.rowsErr
	}
	return r.rows, nil
}

func (r *monitoringRepoStub) RecordDetailAccess(_ context.Context, operatorID, familyID uuid.UUID, filter dto.MonitoringFilter, allowed bool) error {
	r.auditCalls = append(r.auditCalls, auditRecord{operatorID: operatorID, familyID: familyID, filter: filter, allowed: allowed})
	return r.recordErr
}

type hazardServiceStub struct {
	feeds    []dto.HazardFeed
	feedsErr error
	calls    int
}

var _ contracts.HazardService = (*hazardServiceStub)(nil)

func (h *hazardServiceStub) ListHazardFeeds(context.Context) ([]dto.HazardFeed, error) {
	h.calls++
	if h.feedsErr != nil {
		return nil, h.feedsErr
	}
	out := make([]dto.HazardFeed, len(h.feeds))
	for i, f := range h.feeds {
		out[i] = f
		if f.Items != nil {
			out[i].Items = append([]dto.Hazard(nil), f.Items...)
		}
	}
	return out, nil
}

func (h *hazardServiceStub) GetHazardFeed(context.Context, string) (dto.HazardFeed, error) {
	return dto.HazardFeed{}, nil
}

func floatPtr(v float64) *float64 { return &v }

func TestGetMonitoringSnapshotValidationAndScoping(t *testing.T) {
	cityID := "city-1"
	district1 := "dist-1"
	district2 := "dist-2"
	otherCity := "city-2"

	t.Run("invalid filter fails before repo calls", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			filter dto.MonitoringFilter
		}{
			{"only lat", dto.MonitoringFilter{CenterLat: floatPtr(-6.2)}},
			{"missing radius", dto.MonitoringFilter{CenterLat: floatPtr(-6.2), CenterLng: floatPtr(106.8)}},
			{"lat out of range", dto.MonitoringFilter{CenterLat: floatPtr(91), CenterLng: floatPtr(106.8), RadiusM: floatPtr(100)}},
			{"lng out of range", dto.MonitoringFilter{CenterLat: floatPtr(-6.2), CenterLng: floatPtr(-181), RadiusM: floatPtr(100)}},
			{"radius zero", dto.MonitoringFilter{CenterLat: floatPtr(-6.2), CenterLng: floatPtr(106.8), RadiusM: floatPtr(0)}},
			{"radius over max", dto.MonitoringFilter{CenterLat: floatPtr(-6.2), CenterLng: floatPtr(106.8), RadiusM: floatPtr(100001)}},
			{"nan lat", dto.MonitoringFilter{CenterLat: floatPtr(math.NaN()), CenterLng: floatPtr(106.8), RadiusM: floatPtr(100)}},
			{"context_id too long", dto.MonitoringFilter{ContextID: strings.Repeat("c", 101)}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := &monitoringRepoStub{}
				svc := service.NewMonitoringService(repo, nil)
				_, _, err := svc.GetMonitoringSnapshot(t.Context(), uuid.New(), tc.filter)
				var invalid errx.Invalid
				if !errors.As(err, &invalid) {
					t.Fatalf("expected errx.Invalid, got %v", err)
				}
				if repo.scopedCalls != 0 || repo.visibleCalls != 0 {
					t.Fatalf("expected 0 repo calls, got scoped=%d visible=%d", repo.scopedCalls, repo.visibleCalls)
				}
			})
		}
	})

	t.Run("valid max boundaries succeed", func(t *testing.T) {
		repo := &monitoringRepoStub{
			regions: []dto.OperatorRegion{{ID: district1, ParentID: &cityID, Level: "district", BoundaryJSON: `{"type":"Polygon"}`}},
		}
		svc := service.NewMonitoringService(repo, nil)
		_, districts, err := svc.GetMonitoringSnapshot(t.Context(), uuid.New(), dto.MonitoringFilter{
			CenterLat: floatPtr(-90),
			CenterLng: floatPtr(180),
			RadiusM:   floatPtr(100000),
			ContextID: strings.Repeat("x", 100),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(districts) != 1 || string(districts[0].Boundary) != `{"type":"Polygon"}` {
			t.Fatalf("unexpected districts: %+v", districts)
		}
	})

	t.Run("scoping forbidden, parent mismatch, and repo errors", func(t *testing.T) {
		baseRegions := []dto.OperatorRegion{
			{ID: cityID, Level: "city"},
			{ID: otherCity, Level: "city"},
			{ID: district1, ParentID: &cityID, Level: "district"},
			{ID: district2, ParentID: &otherCity, Level: "district"},
		}
		for _, tc := range []struct {
			name   string
			filter dto.MonitoringFilter
			want   error
		}{
			{"city not in scope", dto.MonitoringFilter{CityID: "unknown-city"}, errx.Forbidden},
			{"district id passed as city", dto.MonitoringFilter{CityID: district1}, errx.Forbidden},
			{"district not in scope", dto.MonitoringFilter{DistrictID: "unknown-dist"}, errx.Forbidden},
			{"district belongs to different city", dto.MonitoringFilter{CityID: cityID, DistrictID: district2}, errx.Invalid("")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := &monitoringRepoStub{regions: baseRegions}
				svc := service.NewMonitoringService(repo, nil)
				_, _, err := svc.GetMonitoringSnapshot(t.Context(), uuid.New(), tc.filter)
				var wantInvalid errx.Invalid
				if errors.As(tc.want, &wantInvalid) {
					var gotInvalid errx.Invalid
					if !errors.As(err, &gotInvalid) {
						t.Fatalf("expected errx.Invalid, got %v", err)
					}
				} else if !errors.Is(err, tc.want) {
					t.Fatalf("expected %v, got %v", tc.want, err)
				}
				if repo.visibleCalls != 0 {
					t.Fatalf("expected ListVisibleMembers not called, got %d", repo.visibleCalls)
				}
			})
		}

		regErr := errors.New("regions failure")
		repoErr1 := &monitoringRepoStub{regionsErr: regErr}
		if _, _, err := service.NewMonitoringService(repoErr1, nil).GetMonitoringSnapshot(t.Context(), uuid.New(), dto.MonitoringFilter{}); !errors.Is(err, regErr) {
			t.Fatalf("expected regions error, got %v", err)
		}

		visErr := errors.New("rows failure")
		repoErr2 := &monitoringRepoStub{regions: baseRegions, rowsErr: visErr}
		if _, _, err := service.NewMonitoringService(repoErr2, nil).GetMonitoringSnapshot(t.Context(), uuid.New(), dto.MonitoringFilter{}); !errors.Is(err, visErr) {
			t.Fatalf("expected rows error, got %v", err)
		}
	})
}

func TestGetMonitoringSnapshotAggregationSortingAndCoverage(t *testing.T) {
	cityID := "city-1"
	d1, d2 := "dist-1", "dist-2"
	regions := []dto.OperatorRegion{
		{ID: cityID, Level: "city"},
		{ID: d1, ParentID: &cityID, Level: "district", BoundaryJSON: `{}`},
		{ID: d2, ParentID: &cityID, Level: "district", BoundaryJSON: ``},
	}

	t.Run("empty rows produces non-nil empty slices and zeroed districts", func(t *testing.T) {
		repo := &monitoringRepoStub{regions: regions}
		snap, districts, err := service.NewMonitoringService(repo, nil).GetMonitoringSnapshot(t.Context(), uuid.New(), dto.MonitoringFilter{CityID: cityID})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(districts) != 2 || snap.Families == nil || len(snap.Families) != 0 || snap.Members == nil || len(snap.Members) != 0 {
			t.Fatalf("expected non-nil empty collections and 2 districts, got districts=%d snap=%+v", len(districts), snap)
		}
		if *snap.Districts[d1] != (dto.MonitoringCounts{}) || *snap.Districts[d2] != (dto.MonitoringCounts{}) {
			t.Fatalf("expected zeroed district counts, got %+v", snap.Districts)
		}
		if districts[1].Boundary != nil {
			t.Fatalf("expected nil Boundary for empty BoundaryJSON, got %q", string(districts[1].Boundary))
		}
		if _, err := json.Marshal(districts); err != nil {
			t.Fatalf("expected districts with empty BoundaryJSON to marshal cleanly, got %v", err)
		}
	})

	t.Run("whitespace BoundaryJSON leaves Boundary nil and marshals cleanly", func(t *testing.T) {
		repo := &monitoringRepoStub{
			regions: []dto.OperatorRegion{{ID: d1, ParentID: &cityID, Level: "district", BoundaryJSON: "   \t\n "}},
		}
		_, districts, err := service.NewMonitoringService(repo, nil).GetMonitoringSnapshot(t.Context(), uuid.New(), dto.MonitoringFilter{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(districts) != 1 || districts[0].Boundary != nil {
			t.Fatalf("expected nil Boundary for whitespace BoundaryJSON, got %+v", districts)
		}
		if _, err := json.Marshal(districts); err != nil {
			t.Fatalf("expected districts with whitespace BoundaryJSON to marshal cleanly, got %v", err)
		}
	})

	t.Run("multi-district family counting, freshness, coverage, and deterministic sorting", func(t *testing.T) {
		now := time.Now().UTC()
		famSafeA := uuid.MustParse("00000000-0000-4000-8000-00000000000a")
		famSafeB := uuid.MustParse("00000000-0000-4000-8000-00000000000b")
		famIncomplete := uuid.MustParse("00000000-0000-4000-8000-00000000000c")
		famSOS := uuid.MustParse("00000000-0000-4000-8000-00000000000d")

		u1, u2, u3, u4, u5 := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
		rows := []entity.MonitoringRow{
			// Two members in same family and same district -> 1 family in d1, 1 in d2 (cross-district)
			{FamilyID: famSafeB, FamilyName: "B", Complete: true, UserID: u1, DistrictID: d1, RecordedAt: now.Add(-25 * time.Minute), Safety: "safe"},
			{FamilyID: famSafeB, FamilyName: "B", Complete: true, UserID: u2, DistrictID: d1, RecordedAt: now.Add(-10 * time.Minute), Safety: "safe"},
			{FamilyID: famSafeB, FamilyName: "B", Complete: true, UserID: u3, DistrictID: d2, RecordedAt: now.Add(-31 * time.Minute), Safety: "safe"},
			// Safe complete family A (should sort before B by UUID)
			{FamilyID: famSafeA, FamilyName: "A", Complete: true, UserID: u4, DistrictID: d2, RecordedAt: now, Safety: "safe"},
			// Incomplete family with safe member -> unconfirmed
			{FamilyID: famIncomplete, FamilyName: "C", Complete: false, UserID: u5, DistrictID: d1, RecordedAt: now, Safety: "safe"},
			// Incomplete family with sos member -> sos (sorts first)
			{FamilyID: famSOS, FamilyName: "D", Complete: false, UserID: uuid.New(), DistrictID: "unmapped-district", RecordedAt: now, Safety: "sos"},
		}
		repo := &monitoringRepoStub{regions: regions, rows: rows}
		snap, _, err := service.NewMonitoringService(repo, nil).GetMonitoringSnapshot(t.Context(), uuid.New(), dto.MonitoringFilter{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if snap.KPI != (dto.MonitoringCounts{Users: 6, Families: 4, Safe: 5, SOS: 1, Stale: 1}) {
			t.Fatalf("unexpected KPI: %+v", snap.KPI)
		}
		if *snap.Districts[d1] != (dto.MonitoringCounts{Users: 3, Families: 2, Safe: 3}) {
			t.Fatalf("unexpected d1 counts: %+v", *snap.Districts[d1])
		}
		if *snap.Districts[d2] != (dto.MonitoringCounts{Users: 2, Families: 2, Safe: 2, Stale: 1}) {
			t.Fatalf("unexpected d2 counts: %+v", *snap.Districts[d2])
		}
		wantOrder := []uuid.UUID{famSOS, famSafeA, famSafeB, famIncomplete}
		wantSafety := []string{"sos", "safe", "safe", "unconfirmed"}
		for i := range wantOrder {
			if snap.Families[i].ID != wantOrder[i] || snap.Families[i].Safety != wantSafety[i] {
				t.Fatalf("family[%d] = (%s, %s), want (%s, %s)", i, snap.Families[i].ID, snap.Families[i].Safety, wantOrder[i], wantSafety[i])
			}
		}
	})
}
