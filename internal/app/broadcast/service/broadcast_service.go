package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/pkg/sms"
)

const (
	simulationMode          = "simulation"
	previewTTL              = 5 * time.Minute
	maxSimulationRecipients = 25
)

func (s *broadcastService) CreatePreview(ctx context.Context, operatorID uuid.UUID, req dto.BroadcastPreviewRequest) (dto.BroadcastPreviewResponse, error) {
	if s.selector == nil {
		return dto.BroadcastPreviewResponse{}, errx.BroadcastUnavailable
	}
	switch req.Category {
	case "hazard_information", "check_in_request", "evacuation_instruction", "shelter_update":
	default:
		return dto.BroadcastPreviewResponse{}, errx.Invalid("invalid broadcast category")
	}
	message := strings.TrimSpace(req.Message)
	if message == "" || !utf8.ValidString(message) || utf8.RuneCountInString(message) > 480 {
		return dto.BroadcastPreviewResponse{}, errx.Invalid("message must contain 1 to 480 characters")
	}
	message = "[SIMULASI CUAK] " + message
	snapshot, _, err := s.monitoringService.GetMonitoringSnapshot(ctx, operatorID, req.Filter)
	if err != nil {
		return dto.BroadcastPreviewResponse{}, err
	}
	selection, err := s.selector.selectRecipients(snapshot.Members)
	if err != nil {
		return dto.BroadcastPreviewResponse{}, err
	}
	if len(selection.recipients) > maxSimulationRecipients {
		return dto.BroadcastPreviewResponse{}, errx.Invalid("simulation allows at most 25 unique numbers; narrow the area filter")
	}
	filterJSON, err := json.Marshal(snapshot.Filter)
	if err != nil {
		return dto.BroadcastPreviewResponse{}, err
	}
	digest, err := selection.digest()
	if err != nil {
		return dto.BroadcastPreviewResponse{}, err
	}
	preview := entity.BroadcastPreview{ID: uuid.New(), OperatorID: operatorID, FilterJSON: string(filterJSON),
		Message: message, Category: req.Category, SelectionHash: digest, ExpiresAt: time.Now().UTC().Add(previewTTL)}
	err = s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		if err := s.broadcastRepo.InsertPreview(txCtx, preview); err != nil {
			return err
		}
		return s.broadcastRepo.RecordAudit(txCtx, operatorID, "broadcast_preview", preview.ID, preview.FilterJSON)
	})
	if err != nil {
		return dto.BroadcastPreviewResponse{}, err
	}
	encoding, segments := sms.EstimateSegments(message)
	numbers := make([]string, 0, len(selection.recipients))
	for _, recipient := range selection.recipients {
		numbers = append(numbers, recipient.MaskedPhone)
	}
	return dto.BroadcastPreviewResponse{
		ID: preview.ID, Mode: simulationMode, ExpiresAt: preview.ExpiresAt, Category: preview.Category, Message: preview.Message,
		Candidates: len(snapshot.Members), FreshUsers: selection.freshUsers, EligibleUsers: selection.eligibleUsers, UniqueNumbers: len(numbers),
		MaskedNumbers: numbers, Exclusions: selection.exclusions, Encoding: encoding, Segments: segments,
	}, nil
}

func (s *broadcastService) ConfirmBroadcast(ctx context.Context, operatorID uuid.UUID, token, key string, req dto.BroadcastConfirmRequest) (dto.BroadcastBatchResponse, error) {
	if s.selector == nil {
		return dto.BroadcastBatchResponse{}, errx.BroadcastUnavailable
	}
	key = strings.TrimSpace(key)
	if req.PreviewID == uuid.Nil || key == "" || len(key) > 128 {
		return dto.BroadcastBatchResponse{}, errx.Invalid("preview_id and Idempotency-Key (1 to 128 bytes) are required")
	}
	var result dto.BroadcastBatchResponse
	err := s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		if err := s.broadcastRepo.LockOperator(txCtx, operatorID); err != nil {
			return err
		}
		operator, err := s.identityService.Operator(txCtx, token)
		if err != nil {
			return err
		}
		if operator.ID != operatorID {
			return errx.Unauthorized
		}
		batch, err := s.broadcastRepo.GetBatchByKey(txCtx, operatorID, key)
		if err != nil {
			return err
		}
		if batch != nil {
			if batch.PreviewID != req.PreviewID {
				return errx.Conflict
			}
			result, err = s.batchResponse(txCtx, *batch)
			return err
		}
		preview, err := s.broadcastRepo.GetPreview(txCtx, operatorID, req.PreviewID, true)
		if err != nil {
			return err
		}
		batch, err = s.broadcastRepo.GetBatchByPreview(txCtx, operatorID, preview.ID)
		if err != nil {
			return err
		}
		if batch == nil {
			created, err := s.createBatch(txCtx, preview)
			if err != nil {
				return err
			}
			batch = &created
		}
		if err := s.broadcastRepo.InsertIdempotencyKey(txCtx, operatorID, key, batch.ID); err != nil {
			return err
		}
		result, err = s.batchResponse(txCtx, *batch)
		return err
	})
	return result, err
}

func (s *broadcastService) createBatch(ctx context.Context, preview entity.BroadcastPreview) (entity.BroadcastBatch, error) {
	if !time.Now().Before(preview.ExpiresAt) {
		return entity.BroadcastBatch{}, errx.BroadcastPreviewChanged
	}
	var filter dto.MonitoringFilter
	if err := json.Unmarshal([]byte(preview.FilterJSON), &filter); err != nil {
		return entity.BroadcastBatch{}, err
	}
	snapshot, _, err := s.monitoringService.GetMonitoringSnapshot(ctx, preview.OperatorID, filter)
	if errors.Is(err, errx.Forbidden) {
		return entity.BroadcastBatch{}, errx.BroadcastPreviewChanged
	}
	if err != nil {
		return entity.BroadcastBatch{}, err
	}
	selection, err := s.selector.selectRecipients(snapshot.Members)
	if err != nil {
		return entity.BroadcastBatch{}, err
	}
	digest, err := selection.digest()
	if err != nil {
		return entity.BroadcastBatch{}, err
	}
	if !bytes.Equal(digest, preview.SelectionHash) {
		return entity.BroadcastBatch{}, errx.BroadcastPreviewChanged
	}
	if len(selection.recipients) == 0 {
		return entity.BroadcastBatch{}, errx.Invalid("preview has no eligible recipients")
	}
	batch, err := s.broadcastRepo.InsertBatch(ctx, entity.BroadcastBatch{ID: uuid.New(), OperatorID: preview.OperatorID, PreviewID: preview.ID})
	if err != nil {
		return batch, err
	}
	if err := s.broadcastRepo.InsertRecipients(ctx, batch.ID, selection.recipients); err != nil {
		return batch, err
	}
	if err := s.broadcastRepo.InsertOutboxEvent(ctx, uuid.New(), batch.ID); err != nil {
		return batch, err
	}
	return batch, s.broadcastRepo.RecordAudit(ctx, preview.OperatorID, "broadcast_confirm", batch.ID, preview.FilterJSON)
}

func (s *broadcastService) GetBroadcastBatch(ctx context.Context, operatorID, batchID uuid.UUID) (dto.BroadcastBatchResponse, error) {
	var result dto.BroadcastBatchResponse
	err := s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		batch, err := s.broadcastRepo.GetBatch(txCtx, operatorID, batchID)
		if err != nil {
			return err
		}
		result, err = s.batchResponse(txCtx, batch)
		return err
	})
	return result, err
}

func (s *broadcastService) batchResponse(ctx context.Context, batch entity.BroadcastBatch) (dto.BroadcastBatchResponse, error) {
	recipients, err := s.broadcastRepo.ListRecipients(ctx, batch.ID)
	if err != nil {
		return dto.BroadcastBatchResponse{}, err
	}
	result := dto.BroadcastBatchResponse{ID: batch.ID, PreviewID: batch.PreviewID, Mode: simulationMode,
		Status: batch.Status, CreatedAt: batch.CreatedAt.UTC(), FinishedAt: batch.FinishedAt,
		Recipients: make([]dto.BroadcastRecipientResult, 0, len(recipients))}
	for _, recipient := range recipients {
		result.Recipients = append(result.Recipients, dto.BroadcastRecipientResult{MaskedPhone: recipient.MaskedPhone, Status: recipient.Status})
	}
	return result, nil
}
