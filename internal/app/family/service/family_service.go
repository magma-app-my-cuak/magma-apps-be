package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (s *familyService) ListFamilies(ctx context.Context, userID uuid.UUID) ([]dto.Family, error) {
	return s.familyRepo.ListFamilies(ctx, userID)
}

func (s *familyService) GetFamilyMap(ctx context.Context, userID, familyID uuid.UUID, contextID string) ([]dto.FamilyMember, error) {
	if len(contextID) > 128 {
		return nil, errx.Invalid("context_id is too long")
	}
	members, err := s.familyRepo.GetFamilyMembers(ctx, userID, familyID, contextID)
	if err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return nil, errx.Forbidden
	}
	now := time.Now().UTC()
	for index := range members {
		member := &members[index]
		member.SafetyStatus = "unconfirmed"
		if member.SOSActive {
			member.SafetyStatus = "sos"
		} else if member.CheckInAt != nil && member.CheckInAt.Add(6*time.Hour).After(now) {
			member.SafetyStatus = "safe"
		}
		if member.CheckInAt != nil {
			checkInAt := member.CheckInAt.UTC()
			member.CheckInAt = &checkInAt
		}
		member.LocationFreshness = "unknown"
		if member.RecordedAt != nil {
			recordedAt := member.RecordedAt.UTC()
			member.RecordedAt = &recordedAt
			member.LocationFreshness = "fresh"
			if recordedAt.Before(now.Add(-30 * time.Minute)) {
				member.LocationFreshness = "stale"
			}
		}
	}
	return members, nil
}
