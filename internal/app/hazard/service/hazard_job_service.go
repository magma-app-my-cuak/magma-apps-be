package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type TxRunner interface {
	WithinTransaction(context.Context, func(context.Context) error) error
}

type noopTransactor struct{}

func (noopTransactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type hazardJobService struct {
	hazardRepo contracts.HazardRepository
	source     contracts.HazardSource
	tx         TxRunner
}

var _ contracts.HazardJobService = (*hazardJobService)(nil)

func NewHazardJobService(hazardRepo contracts.HazardRepository, source contracts.HazardSource) contracts.HazardJobService {
	return NewHazardJobServiceWithTransactor(hazardRepo, source, nil)
}

func NewHazardJobServiceWithTransactor(hazardRepo contracts.HazardRepository, source contracts.HazardSource, tx TxRunner) contracts.HazardJobService {
	if tx == nil {
		tx = noopTransactor{}
	} else if dbTx, ok := tx.(database.Transactor); ok && dbTx == (database.Transactor{}) {
		tx = noopTransactor{}
	}
	return &hazardJobService{hazardRepo: hazardRepo, source: source, tx: tx}
}

func (s *hazardJobService) SyncHazardFeed(ctx context.Context, feed string) error {
	started := time.Now().UTC()
	items, raw, err := s.source.FetchHazardFeed(ctx, feed)
	if err != nil {
		return err
	}

	return s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		prev, found, err := s.hazardRepo.GetLiveHazardSnapshot(txCtx, feed)
		if err != nil {
			return err
		}
		if found && started.Before(prev.FetchedAt) {
			return nil
		}
		if err := s.hazardRepo.UpsertHazardSnapshot(txCtx, feed, items, raw, started); err != nil {
			return err
		}
		if !found {
			return nil
		}

		var prevItems []dto.Hazard
		if strings.TrimSpace(prev.ItemsJSON) != "" {
			if err := json.Unmarshal([]byte(prev.ItemsJSON), &prevItems); err != nil {
				return err
			}
		}

		alerts := diffMaterialHazards(feed, prevItems, items)
		for _, alert := range alerts {
			payloadBytes, err := json.Marshal(alert)
			if err != nil {
				return err
			}
			if err := s.hazardRepo.EnqueueHazardOutbox(txCtx, uuid.New(), "magma_hazard", payloadBytes); err != nil {
				return err
			}
		}
		return nil
	})
}

func diffMaterialHazards(feed string, prevItems, nextItems []dto.Hazard) []dto.MagmaHazardOutboxPayload {
	prevByID := make(map[string]dto.Hazard, len(prevItems))
	for _, item := range prevItems {
		if id := strings.TrimSpace(item.ID); id != "" {
			prevByID[id] = item
		}
	}

	var alerts []dto.MagmaHazardOutboxPayload
	for _, next := range nextItems {
		id := strings.TrimSpace(next.ID)
		if id == "" {
			continue
		}
		prev, existed := prevByID[id]

		switch feed {
		case "volcanoes":
			nextLevel := derefInt(next.Level)
			prevLevel := derefInt(prev.Level)
			if nextLevel >= 2 && (!existed || nextLevel > prevLevel) {
				alerts = append(alerts, dto.MagmaHazardOutboxPayload{
					HazardType: "volcano",
					SourceID:   id,
					Title:      next.Title,
					Severity:   volcanoSeverity(nextLevel),
					Lat:        next.Lat,
					Lng:        next.Lng,
				})
			}

		case "earthquakes":
			nextTsunami := derefBool(next.Tsunami)
			prevTsunami := derefBool(prev.Tsunami)
			nextTier, nextSeverity := earthquakeSeverity(next.Magnitude, nextTsunami)
			prevTier, _ := earthquakeSeverity(prev.Magnitude, prevTsunami)
			if !existed || (existed && ((!prevTsunami && nextTsunami) || nextTier > prevTier)) {
				alerts = append(alerts, dto.MagmaHazardOutboxPayload{
					HazardType: "earthquake",
					SourceID:   id,
					Title:      next.Title,
					Severity:   nextSeverity,
					Lat:        next.Lat,
					Lng:        next.Lng,
				})
			}

		case "ground-movements":
			nextLevel := derefInt(next.Level)
			prevLevel := derefInt(prev.Level)
			if !existed || nextLevel > prevLevel {
				severity := "advisory"
				if nextLevel >= 3 {
					severity = "high"
				}
				alerts = append(alerts, dto.MagmaHazardOutboxPayload{
					HazardType: "ground_movement",
					SourceID:   id,
					Title:      next.Title,
					Severity:   severity,
					Lat:        next.Lat,
					Lng:        next.Lng,
				})
			}
		}
	}
	return alerts
}

func volcanoSeverity(level int) string {
	switch level {
	case 4:
		return "awas"
	case 3:
		return "siaga"
	default:
		return "waspada"
	}
}

func earthquakeSeverity(magnitude *float64, tsunami bool) (int, string) {
	if tsunami {
		return 4, "tsunami_warning"
	}
	if magnitude == nil {
		return 2, "moderate"
	}
	switch {
	case *magnitude >= 6.0:
		return 3, "high"
	case *magnitude >= 5.0:
		return 2, "moderate"
	default:
		return 1, "low"
	}
}

func derefInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func derefBool(v *bool) bool {
	if v == nil {
		return false
	}
	return *v
}
