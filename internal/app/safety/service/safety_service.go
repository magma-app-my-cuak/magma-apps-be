package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (s *safetyService) CheckIn(ctx context.Context, userID, familyID uuid.UUID, key string, req dto.CheckInRequest) (dto.SafetyEvent, error) {
	if utf8.RuneCountInString(req.Message) > 140 || len(req.ContextID) > 128 || !validOptionalPoint(req.Point) {
		return dto.SafetyEvent{}, errx.Invalid("invalid check-in message, context, or coordinates")
	}
	return s.mutate(ctx, userID, familyID, "check_in", key, req, func(txCtx context.Context) (dto.SafetyEvent, error) {
		return s.safetyRepo.CreateCheckIn(txCtx, uuid.New(), familyID, userID, req)
	})
}

func (s *safetyService) StartSOS(ctx context.Context, userID, familyID uuid.UUID, key string, point dto.Point) (dto.SafetyEvent, error) {
	if !validOptionalPoint(point) {
		return dto.SafetyEvent{}, errx.Invalid("invalid SOS coordinates")
	}
	return s.mutate(ctx, userID, familyID, "start_sos", key, point, func(txCtx context.Context) (dto.SafetyEvent, error) {
		event, isNew, err := s.safetyRepo.CreateSOS(txCtx, uuid.New(), familyID, userID, point)
		if err != nil {
			return event, err
		}
		if isNew {
			actorCtx, err := s.safetyRepo.GetSOSActorContext(txCtx, familyID, userID)
			if err != nil {
				return dto.SafetyEvent{}, err
			}
			payloadBytes, err := json.Marshal(dto.SOSStartedOutboxPayload{
				SOSID:       event.ID,
				FamilyID:    familyID,
				FamilyName:  actorCtx.FamilyName,
				ActorUserID: userID,
				ActorName:   actorCtx.ActorName,
				Note:        "",
			})
			if err != nil {
				return dto.SafetyEvent{}, err
			}
			if err := s.safetyRepo.EnqueueNotificationOutbox(txCtx, uuid.New(), "sos_started", familyID, userID, payloadBytes); err != nil {
				return dto.SafetyEvent{}, err
			}
		}
		return event, nil
	})
}

func (s *safetyService) ResolveSOS(ctx context.Context, userID, sosID uuid.UUID, key string) (dto.SafetyEvent, error) {
	return s.mutate(ctx, userID, sosID, "resolve_sos", key, nil, func(txCtx context.Context) (dto.SafetyEvent, error) {
		return s.safetyRepo.ResolveSOS(txCtx, sosID)
	})
}

func validOptionalPoint(point dto.Point) bool {
	return (point.Lat == nil && point.Lng == nil) || point.Valid()
}

func (s *safetyService) mutate(ctx context.Context, userID, targetID uuid.UUID, operation, key string, req any, write func(context.Context) (dto.SafetyEvent, error)) (dto.SafetyEvent, error) {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 128 {
		return dto.SafetyEvent{}, errx.Invalid("Idempotency-Key must contain 1 to 128 bytes")
	}
	encoded, err := json.Marshal(struct {
		TargetID uuid.UUID `json:"target_id"`
		Input    any       `json:"input"`
	}{TargetID: targetID, Input: req})
	if err != nil {
		return dto.SafetyEvent{}, err
	}
	requestHash := sha256.Sum256(encoded)
	var result dto.SafetyEvent
	err = s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		if operation == "resolve_sos" {
			if err := s.safetyRepo.LockResolvableSOS(txCtx, userID, targetID); err != nil {
				return err
			}
		} else if err := s.safetyRepo.LockFamilyMember(txCtx, userID, targetID); err != nil {
			return err
		}
		stored, err := s.safetyRepo.GetOrReserveMutation(txCtx, userID, operation, key, requestHash[:])
		if err != nil {
			return err
		}
		if stored != nil {
			return json.Unmarshal(stored, &result)
		}
		result, err = write(txCtx)
		if err != nil {
			return err
		}
		result.CreatedAt = result.CreatedAt.UTC()
		if result.ResolvedAt != nil {
			resolvedAt := result.ResolvedAt.UTC()
			result.ResolvedAt = &resolvedAt
		}
		res, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return s.safetyRepo.SaveMutationResponse(txCtx, userID, operation, key, res)
	})
	return result, err
}
