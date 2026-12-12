package contracts

import (
	"context"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
)

type SafetyRepository interface {
	LockFamilyMember(context.Context, uuid.UUID, uuid.UUID) error
	LockResolvableSOS(context.Context, uuid.UUID, uuid.UUID) error
	CreateCheckIn(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, dto.CheckInRequest) (dto.SafetyEvent, error)
	CreateSOS(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, dto.Point) (dto.SafetyEvent, bool, error)
	GetSOSActorContext(context.Context, uuid.UUID, uuid.UUID) (dto.SOSActorContext, error)
	EnqueueNotificationOutbox(context.Context, uuid.UUID, string, uuid.UUID, uuid.UUID, []byte) error
	ResolveSOS(context.Context, uuid.UUID) (dto.SafetyEvent, error)
	GetOrReserveMutation(context.Context, uuid.UUID, string, string, []byte) ([]byte, error)
	SaveMutationResponse(context.Context, uuid.UUID, string, string, []byte) error
}

type SafetyService interface {
	CheckIn(context.Context, uuid.UUID, uuid.UUID, string, dto.CheckInRequest) (dto.SafetyEvent, error)
	StartSOS(context.Context, uuid.UUID, uuid.UUID, string, dto.Point) (dto.SafetyEvent, error)
	ResolveSOS(context.Context, uuid.UUID, uuid.UUID, string) (dto.SafetyEvent, error)
}
