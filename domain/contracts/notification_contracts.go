package contracts

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
)

type FCMSender interface {
	Enabled() bool
	Send(context.Context, dto.PushMessage) error
}

type NotificationRepository interface {
	ClaimOutboxEvents(context.Context, int, time.Duration) ([]entity.NotificationOutboxEvent, error)
	MarkOutboxPublished(context.Context, uuid.UUID) error
	ClaimOutboxForDelivery(context.Context, uuid.UUID, time.Duration) (entity.NotificationOutboxEvent, error)
	MarkOutboxCompleted(context.Context, uuid.UUID) error
	RecordOutboxFailure(context.Context, uuid.UUID, string, time.Time) error
	ListFamilyDeviceTargets(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID) ([]entity.UserDeviceTarget, error)
	ListHazardDeviceTargets(context.Context, *float64, *float64, float64, bool) ([]entity.UserDeviceTarget, error)
	DeleteUserDeviceByID(context.Context, uuid.UUID) error
}

type NotificationQueue interface {
	EnqueueSendNotification(context.Context, uuid.UUID, dto.SendNotificationJob) error
}

type NotificationJobService interface {
	PublishOutbox(context.Context) error
	ProcessOutboxEvent(context.Context, uuid.UUID) error
}
