package service

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

const detailedMapZoom = 12

func (s *monitoringService) GetDashboard(ctx context.Context, operatorID uuid.UUID, filter dto.MonitoringFilter) (dto.MonitoringDashboard, error) {
	snapshot, _, err := s.GetMonitoringSnapshot(ctx, operatorID, filter)
	if err != nil {
		return dto.MonitoringDashboard{}, err
	}
	feeds, err := s.hazardService.ListHazardFeeds(ctx)
	if err != nil {
		return dto.MonitoringDashboard{}, err
	}
	for i := range feeds {
		feeds[i].Items = nil
	}
	return dto.MonitoringDashboard{MonitoringSnapshot: snapshot, Sources: feeds}, nil
}

func (s *monitoringService) ListFamilies(ctx context.Context, operatorID uuid.UUID, filter dto.MonitoringFilter, limit int, cursor string) (dto.MonitoringFamilyPage, error) {
	if limit < 1 || limit > 100 {
		return dto.MonitoringFamilyPage{}, errx.Invalid("limit must be between 1 and 100")
	}
	snapshot, _, err := s.GetMonitoringSnapshot(ctx, operatorID, filter)
	if err != nil {
		return dto.MonitoringFamilyPage{}, err
	}
	start := 0
	if cursor != "" {
		index := slices.IndexFunc(snapshot.Families, func(family dto.MonitoringFamily) bool { return family.ID.String() == cursor })
		if index < 0 {
			return dto.MonitoringFamilyPage{}, errx.Invalid("cursor is invalid for this filter")
		}
		start = index + 1
	}
	end := min(start+limit, len(snapshot.Families))
	res := dto.MonitoringFamilyPage{Families: snapshot.Families[start:end], AsOf: snapshot.AsOf}
	if end < len(snapshot.Families) {
		cursor := res.Families[len(res.Families)-1].ID.String()
		res.NextCursor = &cursor
	}
	for i := range res.Families {
		res.Families[i].Members = nil
	}
	return res, nil
}

func (s *monitoringService) GetFamilyDetail(ctx context.Context, operatorID, familyID uuid.UUID, filter dto.MonitoringFilter) (dto.MonitoringFamily, error) {
	snapshot, _, err := s.GetMonitoringSnapshot(ctx, operatorID, filter)
	if err != nil {
		return dto.MonitoringFamily{}, err
	}
	index := slices.IndexFunc(snapshot.Families, func(family dto.MonitoringFamily) bool { return family.ID == familyID })
	if err := s.monitoringRepo.RecordDetailAccess(ctx, operatorID, familyID, filter, index >= 0); err != nil {
		return dto.MonitoringFamily{}, err
	}
	if index < 0 {
		return dto.MonitoringFamily{}, errx.NotFound
	}
	return snapshot.Families[index], nil
}

func (s *monitoringService) GetMap(ctx context.Context, operatorID uuid.UUID, filter dto.MonitoringFilter, bbox dto.MonitoringBounds, zoom int) (dto.MonitoringMap, error) {
	if zoom < 0 || zoom > 24 {
		return dto.MonitoringMap{}, errx.Invalid("zoom must be between 0 and 24")
	}
	snapshot, regions, err := s.GetMonitoringSnapshot(ctx, operatorID, filter)
	if err != nil {
		return dto.MonitoringMap{}, err
	}
	feeds, err := s.hazardService.ListHazardFeeds(ctx)
	if err != nil {
		return dto.MonitoringMap{}, err
	}
	visible := map[string]int{}
	markers := []dto.MonitoringFeature{}
	for _, member := range snapshot.Members {
		if !bbox.Contains(member.Lat, member.Lng) {
			continue
		}
		visible[member.DistrictID]++
		if zoom >= detailedMapZoom {
			markers = append(markers, dto.MonitoringFeature{
				Type:       "Feature",
				Geometry:   dto.MonitoringPoint{Type: "Point", Coordinates: [2]float64{member.Lng, member.Lat}},
				Properties: dto.MonitoringMarker{UserID: member.ID, Safety: member.Safety, Freshness: member.Freshness, Exposure: member.Exposure},
			})
		}
	}
	for i := range feeds {
		filtered := []dto.Hazard{}
		for _, hazard := range feeds[i].Items {
			if hazard.Lat == nil || hazard.Lng == nil || bbox.Contains(*hazard.Lat, *hazard.Lng) {
				filtered = append(filtered, hazard)
			}
		}
		feeds[i].Items = filtered
	}
	return dto.MonitoringMap{
		AsOf: snapshot.AsOf, Filter: snapshot.Filter, KPI: snapshot.KPI, Regions: regions,
		VisibleByDistrict: visible, HazardFeeds: feeds, Members: dto.MonitoringFeatureCollection{Type: "FeatureCollection", Features: markers},
	}, nil
}
