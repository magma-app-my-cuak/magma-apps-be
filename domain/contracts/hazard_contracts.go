package contracts

import (
	"context"
	"encoding/json"
	"time"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
)

type HazardRepository interface {
	ListHazardSnapshots(context.Context, bool) ([]entity.HazardSnapshot, error)
	UpsertHazardSnapshot(context.Context, string, []dto.Hazard, json.RawMessage, time.Time) error
}

type HazardService interface {
	ListHazardFeeds(context.Context) ([]dto.HazardFeed, error)
	GetHazardFeed(context.Context, string) (dto.HazardFeed, error)
}

type HazardSource interface {
	FetchHazardFeed(context.Context, string) ([]dto.Hazard, json.RawMessage, error)
}

type HazardJobService interface {
	SyncHazardFeed(context.Context, string) error
}
