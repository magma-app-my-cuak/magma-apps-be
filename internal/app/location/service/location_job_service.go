package service

import (
	"context"
	"time"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
)

const locationRetention = 48 * time.Hour

type locationJobService struct{ locationRepo contracts.LocationRepository }

func NewLocationJobService(locationRepo contracts.LocationRepository) contracts.LocationJobService {
	return &locationJobService{locationRepo: locationRepo}
}

func (s *locationJobService) CleanLocationHistory(ctx context.Context) error {
	return s.locationRepo.DeleteLocationHistoryBefore(ctx, time.Now().UTC().Add(-locationRetention))
}
