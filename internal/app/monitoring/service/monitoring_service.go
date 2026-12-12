package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (s *monitoringService) GetMonitoringSnapshot(ctx context.Context, operatorID uuid.UUID, filter dto.MonitoringFilter) (dto.MonitoringSnapshot, []dto.OperatorRegion, error) {
	snapshot := dto.MonitoringSnapshot{AsOf: time.Now().UTC(), Filter: filter, Districts: map[string]*dto.MonitoringCounts{},
		Families: []dto.MonitoringFamily{}, Members: []dto.MonitoringMember{}}
	snapshot.Cutoff = snapshot.AsOf.Add(-30 * time.Minute)
	if filter.CenterLat != nil || filter.CenterLng != nil || filter.RadiusM != nil {
		if !valid(filter.CenterLat, -90, 90) || !valid(filter.CenterLng, -180, 180) || !valid(filter.RadiusM, 1, 100000) {
			return snapshot, nil, errx.Invalid("radius requires center_lat, center_lng and radius_m (1-100000)")
		}
	}
	if len(filter.ContextID) > 100 {
		return snapshot, nil, errx.Invalid("invalid context_id")
	}
	regions, err := s.monitoringRepo.ListScopedRegions(ctx, operatorID)
	if err != nil {
		return snapshot, nil, err
	}
	for _, requested := range []struct{ id, level string }{{filter.CityID, "city"}, {filter.DistrictID, "district"}} {
		if requested.id == "" {
			continue
		}
		if !slices.ContainsFunc(regions, func(r dto.OperatorRegion) bool { return r.ID == requested.id && r.Level == requested.level }) {
			return snapshot, nil, errx.Forbidden
		}
	}
	if filter.CityID != "" && filter.DistrictID != "" && !slices.ContainsFunc(regions, func(r dto.OperatorRegion) bool {
		return r.ID == filter.DistrictID && r.ParentID != nil && *r.ParentID == filter.CityID
	}) {
		return snapshot, nil, errx.Invalid("district does not belong to city")
	}
	districts := []dto.OperatorRegion{}
	for _, r := range regions {
		if r.Level != "district" || filter.DistrictID != "" && r.ID != filter.DistrictID ||
			filter.CityID != "" && (r.ParentID == nil || *r.ParentID != filter.CityID) {
			continue
		}
		r.Boundary = json.RawMessage(r.BoundaryJSON)
		districts = append(districts, r)
		snapshot.Districts[r.ID] = &dto.MonitoringCounts{}
	}
	rows, err := s.monitoringRepo.ListVisibleMembers(ctx, operatorID, filter, snapshot.AsOf)
	if err != nil {
		return snapshot, nil, err
	}
	members := map[uuid.UUID]int{}
	families := map[uuid.UUID]int{}
	type districtFamily struct {
		District string
		Family   uuid.UUID
	}
	districtFamilies := map[districtFamily]bool{}
	for _, r := range rows {
		member := dto.MonitoringMember{
			ID: r.UserID, Name: r.Name, DistrictID: r.DistrictID,
			Lat: r.Lat, Lng: r.Lng, RecordedAt: r.RecordedAt, Safety: r.Safety,
			Freshness: "fresh", Exposure: "unknown", Phone: r.Phone, AllowSMS: r.AllowSMS,
		}
		if member.RecordedAt.Before(snapshot.Cutoff) {
			member.Freshness = "stale"
		}
		if index, ok := members[member.ID]; !ok {
			members[member.ID] = len(snapshot.Members)
			snapshot.Members = append(snapshot.Members, member)
		} else if priority(member.Safety) < priority(snapshot.Members[index].Safety) {
			snapshot.Members[index].Safety = member.Safety
		}
		index, ok := families[r.FamilyID]
		if !ok {
			index = len(snapshot.Families)
			families[r.FamilyID] = index
			snapshot.Families = append(snapshot.Families, dto.MonitoringFamily{ID: r.FamilyID, Name: r.FamilyName, Complete: r.Complete, Safety: "safe"})
		}
		family := &snapshot.Families[index]
		family.Members = append(family.Members, member)
		family.VisibleMembers++
		switch {
		case member.Safety == "sos":
			family.Safety = "sos"
		case family.Safety == "safe" && (member.Safety != "safe" || !family.Complete):
			family.Safety = "unconfirmed"
		}
		key := districtFamily{member.DistrictID, r.FamilyID}
		if !districtFamilies[key] {
			districtFamilies[key] = true
			if counts := snapshot.Districts[key.District]; counts != nil {
				counts.Families++
			}
		}
	}
	snapshot.KPI.Families = len(snapshot.Families)
	for _, member := range snapshot.Members {
		count(&snapshot.KPI, member)
		if counts := snapshot.Districts[member.DistrictID]; counts != nil {
			count(counts, member)
		}
	}
	slices.SortFunc(snapshot.Families, func(a, b dto.MonitoringFamily) int {
		if diff := priority(a.Safety) - priority(b.Safety); diff != 0 {
			return diff
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})
	return snapshot, districts, nil
}

func valid(value *float64, min, max float64) bool {
	return value != nil && *value >= min && *value <= max
}

func priority(status string) int {
	switch status {
	case "sos":
		return 0
	case "safe":
		return 1
	default:
		return 2
	}
}

func count(kpi *dto.MonitoringCounts, member dto.MonitoringMember) {
	kpi.Users++
	switch member.Safety {
	case "sos":
		kpi.SOS++
	case "safe":
		kpi.Safe++
	default:
		kpi.Unconfirmed++
	}
	if member.Freshness == "stale" {
		kpi.Stale++
	}
}
