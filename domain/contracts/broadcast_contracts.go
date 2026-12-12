package contracts

import (
	"context"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
)

type BroadcastService interface {
	CreatePreview(context.Context, uuid.UUID, dto.BroadcastPreviewRequest) (dto.BroadcastPreviewResponse, error)
	ConfirmBroadcast(context.Context, uuid.UUID, string, string, dto.BroadcastConfirmRequest) (dto.BroadcastBatchResponse, error)
	GetBroadcastBatch(context.Context, uuid.UUID, uuid.UUID) (dto.BroadcastBatchResponse, error)
}

type BroadcastRepository interface {
	InsertPreview(context.Context, entity.BroadcastPreview) error
	LockOperator(context.Context, uuid.UUID) error
	GetPreview(context.Context, uuid.UUID, uuid.UUID, bool) (entity.BroadcastPreview, error)
	GetBatchByKey(context.Context, uuid.UUID, string) (*entity.BroadcastBatch, error)
	GetBatchByPreview(context.Context, uuid.UUID, uuid.UUID) (*entity.BroadcastBatch, error)
	GetBatch(context.Context, uuid.UUID, uuid.UUID) (entity.BroadcastBatch, error)
	LockBatch(context.Context, uuid.UUID) (entity.BroadcastBatch, error)
	InsertBatch(context.Context, entity.BroadcastBatch) (entity.BroadcastBatch, error)
	InsertIdempotencyKey(context.Context, uuid.UUID, string, uuid.UUID) error
	InsertRecipients(context.Context, uuid.UUID, []entity.BroadcastRecipient) error
	ListRecipients(context.Context, uuid.UUID) ([]entity.BroadcastRecipient, error)
	InsertOutboxEvent(context.Context, uuid.UUID, uuid.UUID) error
	RecordAudit(context.Context, uuid.UUID, string, uuid.UUID, string) error
	ClaimOutboxEvents(context.Context) ([]entity.BroadcastOutboxEvent, error)
	MarkOutboxPublished(context.Context, uuid.UUID) error
	SetRecipientStatus(context.Context, uuid.UUID, string, string) error
	FinishBatch(context.Context, uuid.UUID, string) error
	OperatorEnabled(context.Context, uuid.UUID) (bool, error)
}

type BroadcastQueue interface {
	EnqueueSendBatch(context.Context, uuid.UUID, dto.SendBroadcastJob) error
}

type BroadcastJobService interface {
	PublishOutbox(context.Context) error
	SendBatch(context.Context, uuid.UUID) error
}

type BroadcastSimulator interface {
	SimulateSMS(index int) string
}
