package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type broadcastJobService struct {
	broadcastRepo     contracts.BroadcastRepository
	monitoringService contracts.MonitoringService
	broadcastQueue    contracts.BroadcastQueue
	simulator         contracts.BroadcastSimulator
	transactor        database.Transactor
	selector          recipientSelector
}

func NewBroadcastJobService(broadcastRepo contracts.BroadcastRepository, monitoringService contracts.MonitoringService,
	broadcastQueue contracts.BroadcastQueue, simulator contracts.BroadcastSimulator, transactor database.Transactor, secret string) contracts.BroadcastJobService {
	return &broadcastJobService{broadcastRepo: broadcastRepo, monitoringService: monitoringService, broadcastQueue: broadcastQueue,
		simulator: simulator, transactor: transactor, selector: newRecipientSelector(secret)}
}

func (s *broadcastJobService) PublishOutbox(ctx context.Context) error {
	events, err := s.broadcastRepo.ClaimOutboxEvents(ctx)
	if err != nil {
		return err
	}
	var relayErrors error
	for _, event := range events {
		err := s.broadcastQueue.EnqueueSendBatch(ctx, event.ID, dto.SendBroadcastJob{BatchID: event.BatchID})
		if errors.Is(err, errx.BroadcastTaskArchived) {
			err = s.finishArchivedBatch(ctx, event.BatchID)
		}
		if err == nil {
			err = s.broadcastRepo.MarkOutboxPublished(ctx, event.ID)
		}
		relayErrors = errors.Join(relayErrors, err)
	}
	return relayErrors
}

func (s *broadcastJobService) finishArchivedBatch(ctx context.Context, batchID uuid.UUID) error {
	return s.withQueuedBatch(ctx, batchID, func(txCtx context.Context, batch entity.BroadcastBatch, recipients []entity.BroadcastRecipient) error {
		for _, recipient := range recipients {
			if err := s.broadcastRepo.SetRecipientStatus(txCtx, batch.ID, recipient.PhoneHash, "failed"); err != nil {
				return err
			}
		}
		return s.broadcastRepo.FinishBatch(txCtx, batch.ID, "failed")
	})
}

func (s *broadcastJobService) SendBatch(ctx context.Context, batchID uuid.UUID) error {
	if s.selector == nil {
		return errx.BroadcastUnavailable
	}
	return s.withQueuedBatch(ctx, batchID, func(txCtx context.Context, batch entity.BroadcastBatch, recipients []entity.BroadcastRecipient) error {
		current, err := s.currentRecipients(txCtx, batch)
		if err != nil {
			return err
		}
		counts := map[string]int{}
		for index, recipient := range recipients {
			status := recipient.Status
			if status == "queued" {
				allowed, err := stillApproved(recipient, current)
				if err != nil {
					return err
				}
				status = "cancelled"
				if allowed {
					status = s.simulator.SimulateSMS(index)
				}
				if err := s.broadcastRepo.SetRecipientStatus(txCtx, batch.ID, recipient.PhoneHash, status); err != nil {
					return err
				}
			}
			counts[status]++
		}
		return s.broadcastRepo.FinishBatch(txCtx, batch.ID, resultStatus(counts, len(recipients)))
	})
}

func (s *broadcastJobService) withQueuedBatch(ctx context.Context, batchID uuid.UUID,
	process func(context.Context, entity.BroadcastBatch, []entity.BroadcastRecipient) error) error {
	return s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
		batch, err := s.broadcastRepo.LockBatch(txCtx, batchID)
		if err != nil {
			return err
		}
		if batch.Status != "queued" {
			return nil
		}
		recipients, err := s.broadcastRepo.ListRecipients(txCtx, batchID)
		if err != nil {
			return err
		}
		return process(txCtx, batch, recipients)
	})
}

func (s *broadcastJobService) currentRecipients(ctx context.Context, batch entity.BroadcastBatch) (map[string][]uuid.UUID, error) {
	enabled, err := s.broadcastRepo.OperatorEnabled(ctx, batch.OperatorID)
	if err != nil || !enabled {
		return nil, err
	}
	preview, err := s.broadcastRepo.GetPreview(ctx, batch.OperatorID, batch.PreviewID, false)
	if err != nil {
		return nil, err
	}
	var filter dto.MonitoringFilter
	if err := json.Unmarshal([]byte(preview.FilterJSON), &filter); err != nil {
		return nil, err
	}
	snapshot, _, err := s.monitoringService.GetMonitoringSnapshot(ctx, batch.OperatorID, filter)
	if errors.Is(err, errx.Forbidden) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	selection, err := s.selector.selectRecipients(snapshot.Members)
	return selection.usersByPhone, err
}

func stillApproved(recipient entity.BroadcastRecipient, current map[string][]uuid.UUID) (bool, error) {
	users := current[recipient.PhoneHash]
	if len(users) == 0 {
		return false, nil
	}
	var approved []uuid.UUID
	if err := json.Unmarshal([]byte(recipient.ApprovedUsersJSON), &approved); err != nil {
		return false, err
	}
	return slices.ContainsFunc(users, func(userID uuid.UUID) bool { return slices.Contains(approved, userID) }), nil
}

func resultStatus(counts map[string]int, total int) string {
	switch {
	case total == 0 || counts["cancelled"] == total:
		return "cancelled"
	case counts["simulated"] == total:
		return "completed"
	case counts["failed"] == total:
		return "failed"
	case counts["unknown"] == total:
		return "unknown"
	default:
		return "partial"
	}
}
