package contracts

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
)

type LocationRepository interface {
	LockUser(context.Context, uuid.UUID) error
	InsertLocation(context.Context, uuid.UUID, dto.LocationSample) (bool, error)
	GetLatestLocation(context.Context, uuid.UUID) (*dto.LatestLocation, error)
	DeleteLocationHistoryBefore(context.Context, time.Time) error
}

type LocationJobService interface {
	CleanLocationHistory(context.Context) error
}

type LocationService interface {
	StoreLocations(context.Context, uuid.UUID, dto.StoreLocationsRequest) (dto.StoreLocationsResponse, error)
}
