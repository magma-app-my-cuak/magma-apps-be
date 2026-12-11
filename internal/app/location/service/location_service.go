package service

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (s *locationService) StoreLocations(ctx context.Context, userID uuid.UUID, req dto.StoreLocationsRequest) (dto.StoreLocationsResponse, error) {
	samples := req.Locations
	if samples == nil {
		samples = []dto.LocationSample{req.LocationSample}
	} else if req.ClientEventID != uuid.Nil || req.Lat != nil || req.Lng != nil || req.AccuracyM != nil || req.BatteryPct != nil || !req.RecordedAt.IsZero() {
		return dto.StoreLocationsResponse{}, errx.Invalid("send a single location or a locations batch")
	}
	if len(samples) == 0 || len(samples) > 100 {
		return dto.StoreLocationsResponse{}, errx.Invalid("locations batch must contain 1 to 100 samples")
	}
	res := dto.StoreLocationsResponse{Results: make([]dto.LocationResult, 0, len(samples))}
	now := time.Now().UTC()
	err := s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		if err := s.locationRepo.LockUser(txCtx, userID); err != nil {
			return err
		}
		for _, sample := range samples {
			result := dto.LocationResult{ClientEventID: sample.ClientEventID, Status: "rejected", Reason: rejectionReason(sample, now)}
			if result.Reason == "" {
				inserted, err := s.locationRepo.InsertLocation(txCtx, userID, sample)
				if err != nil {
					return err
				}
				result.Status = "duplicate"
				if inserted {
					result.Status = "accepted"
				}
			}
			res.Results = append(res.Results, result)
		}
		latest, err := s.locationRepo.GetLatestLocation(txCtx, userID)
		res.Latest = latest
		return err
	})
	return res, err
}

func rejectionReason(sample dto.LocationSample, now time.Time) string {
	switch {
	case sample.ClientEventID == uuid.Nil:
		return "client_event_id_required"
	case !sample.Point.Valid():
		return "invalid_coordinates"
	case sample.AccuracyM == nil || math.IsNaN(*sample.AccuracyM) || math.IsInf(*sample.AccuracyM, 0) || *sample.AccuracyM < 0:
		return "invalid_accuracy"
	case sample.BatteryPct != nil && (*sample.BatteryPct < 0 || *sample.BatteryPct > 100):
		return "invalid_battery"
	case sample.RecordedAt.IsZero() || sample.RecordedAt.After(now.Add(5*time.Minute)):
		return "invalid_recorded_at"
	case sample.RecordedAt.Before(now.Add(-locationRetention)):
		return "outside_retention_window"
	default:
		return ""
	}
}
