package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/family/validate"
)

func (s *familyService) CreatePing(ctx context.Context, userID, familyID uuid.UUID, req dto.CreatePingRequest) (dto.FamilyPing, error) {
	if req.TargetUserID != nil && *req.TargetUserID == uuid.Nil {
		return dto.FamilyPing{}, errx.Invalid("target_user_id must be a valid uuid")
	}
	message, ok := validate.OptionalTrimmedRuneMax(req.Message, 140)
	if !ok {
		return dto.FamilyPing{}, errx.Invalid("message must be 140 characters or fewer")
	}

	var ping dto.FamilyPing
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		actorCtx, err := s.familyRepo.GetPingActorContext(txCtx, familyID, userID)
		if err != nil {
			return err
		}
		if req.TargetUserID != nil {
			isTargetMember, err := s.familyRepo.IsFamilyMember(txCtx, familyID, *req.TargetUserID)
			if err != nil {
				return err
			}
			if !isTargetMember {
				return errx.NotFound
			}
		}

		created, err := s.familyRepo.CreatePing(txCtx, uuid.New(), familyID, userID, req.TargetUserID, message)
		if err != nil {
			return err
		}
		created.CreatedAt = created.CreatedAt.UTC()

		msgValue := ""
		if created.Message != nil {
			msgValue = *created.Message
		}
		payloadMap := map[string]any{
			"ping_id":        created.ID,
			"family_id":      familyID,
			"family_name":    actorCtx.FamilyName,
			"actor_user_id":  userID,
			"actor_name":     actorCtx.ActorName,
			"target_user_id": created.TargetUserID,
			"message":        msgValue,
		}
		payloadBytes, err := json.Marshal(payloadMap)
		if err != nil {
			return err
		}
		if err := s.familyRepo.EnqueueNotificationOutbox(txCtx, uuid.New(), "family_ping", familyID, userID, payloadBytes); err != nil {
			return err
		}
		ping = created
		return nil
	})
	return ping, err
}

func (s *familyService) GetTimeline(ctx context.Context, userID, familyID uuid.UUID, limit int) ([]dto.TimelineEvent, error) {
	if limit < 1 || limit > 100 {
		return nil, errx.Invalid("limit must be between 1 and 100")
	}
	isMember, err := s.familyRepo.IsFamilyMember(ctx, familyID, userID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, errx.Forbidden
	}
	records, err := s.familyRepo.ListTimelineRecords(ctx, familyID, limit)
	if err != nil {
		return nil, err
	}
	events := make([]dto.TimelineEvent, 0, len(records))
	for _, rec := range records {
		events = append(events, buildTimelineEvent(rec))
	}
	return events, nil
}

func buildTimelineEvent(rec dto.TimelineRecord) dto.TimelineEvent {
	eventID := rec.ID
	var summary string
	metadata := map[string]any{}

	switch rec.Type {
	case "sos":
		summary = fmt.Sprintf("%s mengirim sinyal SOS", rec.ActorName)
		metadata["sos_id"] = rec.ID
		addCoordsMetadata(metadata, rec.Lat, rec.Lng)
	case "sos_resolved":
		eventID = uuid.NewSHA1(rec.ID, []byte("sos_resolved"))
		subjectName := rec.ActorName
		if rec.SubjectName != nil && *rec.SubjectName != "" {
			subjectName = *rec.SubjectName
		}
		summary = fmt.Sprintf("SOS %s telah diselesaikan", subjectName)
		metadata["sos_id"] = rec.ID
		if rec.SubjectUserID != nil {
			metadata["subject_user_id"] = *rec.SubjectUserID
		}
		if rec.SubjectName != nil {
			metadata["subject_name"] = *rec.SubjectName
		}
		addCoordsMetadata(metadata, rec.Lat, rec.Lng)
	case "checkin":
		summary = fmt.Sprintf("%s check-in aman", rec.ActorName)
		if rec.Message != nil && *rec.Message != "" {
			metadata["message"] = *rec.Message
		}
		addCoordsMetadata(metadata, rec.Lat, rec.Lng)
	case "ping":
		if rec.TargetName != nil && *rec.TargetName != "" {
			summary = fmt.Sprintf("%s mengirim ping ke %s", rec.ActorName, *rec.TargetName)
		} else {
			summary = fmt.Sprintf("%s mengirim ping ke keluarga", rec.ActorName)
		}
		if rec.TargetUserID != nil {
			metadata["target_user_id"] = *rec.TargetUserID
		}
		if rec.TargetName != nil {
			metadata["target_name"] = *rec.TargetName
		}
		if rec.Message != nil && *rec.Message != "" {
			metadata["message"] = *rec.Message
		}
	case "place_added":
		placeName := ""
		if rec.PlaceName != nil {
			placeName = *rec.PlaceName
			metadata["place_name"] = *rec.PlaceName
		}
		if rec.PlaceCategory != nil {
			metadata["category"] = *rec.PlaceCategory
		}
		summary = fmt.Sprintf("%s menambahkan lokasi %s", rec.ActorName, placeName)
		addCoordsMetadata(metadata, rec.Lat, rec.Lng)
	default:
		summary = rec.ActorName
	}

	if len(metadata) == 0 {
		metadata = nil
	}

	return dto.TimelineEvent{
		ID:          eventID,
		Type:        rec.Type,
		ActorUserID: rec.ActorUserID,
		ActorName:   rec.ActorName,
		Summary:     summary,
		CreatedAt:   rec.CreatedAt.UTC(),
		Metadata:    metadata,
	}
}

func addCoordsMetadata(metadata map[string]any, lat, lng *float64) {
	if lat != nil && lng != nil {
		metadata["lat"] = *lat
		metadata["lng"] = *lng
	}
}
