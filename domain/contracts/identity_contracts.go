package contracts

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
)

type IDTokenVerifier interface {
	Verify(context.Context, string) (string, error)
}

type IdentityRepository interface {
	ResolveFirebaseUser(context.Context, uuid.UUID, string) (uuid.UUID, error)
	UserExists(context.Context, uuid.UUID) (bool, error)
	OperatorCredentials(context.Context, string) (uuid.UUID, string, error)
	CreateOperatorSession(context.Context, uuid.UUID, []byte, time.Time, string) error
	GetOperatorSession(context.Context, []byte) (dto.Operator, error)
	ListOperatorRegions(context.Context, uuid.UUID, string, bool) ([]dto.OperatorRegion, error)
	RevokeOperatorSession(context.Context, []byte) error
	UpsertOperator(context.Context, uuid.UUID, string, string) (uuid.UUID, error)
	AssignOperatorRegion(context.Context, uuid.UUID, string) error
	RevokeOperatorSessions(context.Context, uuid.UUID) error
}

type IdentityService interface {
	LoginMobile(context.Context, dto.MobileLoginRequest) (dto.MobileSession, error)
	MobileUser(string) (uuid.UUID, error)
	LoginOperator(context.Context, dto.OperatorLoginRequest) (string, time.Time, error)
	Operator(context.Context, string) (dto.Operator, error)
	ListOperatorRegions(context.Context, uuid.UUID, string) ([]dto.OperatorRegion, error)
	LogoutOperator(context.Context, string) error
	ProvisionOperator(context.Context, string, string, string) error
}
