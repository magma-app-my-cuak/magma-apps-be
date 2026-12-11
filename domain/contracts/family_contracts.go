package contracts

import (
	"context"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
)

type FamilyRepository interface {
	ListFamilies(context.Context, uuid.UUID) ([]dto.Family, error)
	GetFamilyMembers(context.Context, uuid.UUID, uuid.UUID, string) ([]dto.FamilyMember, error)
}

type FamilyService interface {
	ListFamilies(context.Context, uuid.UUID) ([]dto.Family, error)
	GetFamilyMap(context.Context, uuid.UUID, uuid.UUID, string) ([]dto.FamilyMember, error)
}
