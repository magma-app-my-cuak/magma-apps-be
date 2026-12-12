package service

import (
	"context"
	"time"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
)

type hazardJobService struct {
	hazardRepo contracts.HazardRepository
	source     contracts.HazardSource
}

func NewHazardJobService(hazardRepo contracts.HazardRepository, source contracts.HazardSource) contracts.HazardJobService {
	return &hazardJobService{hazardRepo: hazardRepo, source: source}
}

func (s *hazardJobService) SyncHazardFeed(ctx context.Context, feed string) error {
	started := time.Now().UTC()
	items, raw, err := s.source.FetchHazardFeed(ctx, feed)
	if err != nil {
		return err
	}
	return s.hazardRepo.UpsertHazardSnapshot(ctx, feed, items, raw, started)
}
