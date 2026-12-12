package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (s *hazardService) ListHazardFeeds(ctx context.Context) ([]dto.HazardFeed, error) {
	snapshots, err := s.hazardRepo.ListHazardSnapshots(ctx, s.demo)
	if err != nil {
		return nil, err
	}
	byFeed := map[string]entity.HazardSnapshot{}
	for _, row := range snapshots {
		byFeed[row.Feed] = row
	}
	result := make([]dto.HazardFeed, 0, 3)
	now := time.Now().UTC()
	for _, feed := range []string{"volcanoes", "earthquakes", "ground-movements"} {
		snapshot, ok := byFeed[feed]
		if !ok {
			result = append(result, dto.HazardFeed{Feed: feed, Source: "MAGMA Indonesia", Status: "unavailable", Coverage: "unknown"})
			continue
		}
		fetchedAt := snapshot.FetchedAt.UTC()
		row := dto.HazardFeed{Feed: feed, Mode: snapshot.Mode, FetchedAt: &fetchedAt, Source: "MAGMA Indonesia", Status: "available", Coverage: "indonesia"}
		ttl := 6 * time.Minute
		if feed == "volcanoes" {
			ttl = 25 * time.Minute
		}
		if row.Mode == "simulation" {
			row.Source, row.Coverage = "demo fixture", "demo"
		} else if now.Sub(fetchedAt) > ttl {
			row.Status, row.Stale = "stale", true
		}
		if err := json.Unmarshal([]byte(snapshot.ItemsJSON), &row.Items); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, nil
}

func (s *hazardService) GetHazardFeed(ctx context.Context, feed string) (dto.HazardFeed, error) {
	feeds, err := s.ListHazardFeeds(ctx)
	if err != nil {
		return dto.HazardFeed{}, err
	}
	for _, item := range feeds {
		if item.Feed == feed {
			return item, nil
		}
	}
	return dto.HazardFeed{}, errx.NotFound
}
