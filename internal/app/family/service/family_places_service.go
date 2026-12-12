package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/family/validate"
)

func (s *familyService) ListPlaces(ctx context.Context, userID, familyID uuid.UUID) ([]dto.FamilyPlace, error) {
	isMember, err := s.familyRepo.IsFamilyMember(ctx, familyID, userID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, errx.Forbidden
	}
	places, err := s.familyRepo.ListPlaces(ctx, familyID)
	if err != nil {
		return nil, err
	}
	if places == nil {
		places = []dto.FamilyPlace{}
	}
	for i := range places {
		places[i].CreatedAt = places[i].CreatedAt.UTC()
	}
	return places, nil
}

func (s *familyService) CreatePlace(ctx context.Context, userID, familyID uuid.UUID, req dto.CreatePlaceRequest) (dto.FamilyPlace, error) {
	name, ok := validate.TrimmedRuneRange(req.Name, 1, 120)
	if !ok {
		return dto.FamilyPlace{}, errx.Invalid("place name must be between 1 and 120 characters")
	}
	if !validate.ValidPlaceCategory(req.Category) {
		return dto.FamilyPlace{}, errx.Invalid("invalid place category")
	}
	address, ok := validate.OptionalTrimmedRuneMax(req.Address, 255)
	if !ok {
		return dto.FamilyPlace{}, errx.Invalid("address must be 255 characters or fewer")
	}
	if !validate.ValidCoordinates(req.Lat, req.Lng) {
		return dto.FamilyPlace{}, errx.Invalid("lat and lng must be valid coordinates")
	}
	radiusM, ok := validate.ValidRadiusM(req.RadiusM, 100, 50000)
	if !ok {
		return dto.FamilyPlace{}, errx.Invalid("radius_m must be greater than 0 and at most 50000")
	}

	isMember, err := s.familyRepo.IsFamilyMember(ctx, familyID, userID)
	if err != nil {
		return dto.FamilyPlace{}, err
	}
	if !isMember {
		return dto.FamilyPlace{}, errx.Forbidden
	}

	creator := userID
	place := dto.FamilyPlace{
		ID:        uuid.New(),
		FamilyID:  familyID,
		Name:      name,
		Category:  req.Category,
		Address:   address,
		Lat:       *req.Lat,
		Lng:       *req.Lng,
		RadiusM:   radiusM,
		CreatedBy: &creator,
	}
	created, err := s.familyRepo.CreatePlace(ctx, place)
	if err != nil {
		return dto.FamilyPlace{}, err
	}
	created.CreatedAt = created.CreatedAt.UTC()
	return created, nil
}

func (s *familyService) DeletePlace(ctx context.Context, userID, familyID, placeID uuid.UUID) (dto.DeleteStatus, error) {
	isMember, err := s.familyRepo.IsFamilyMember(ctx, familyID, userID)
	if err != nil {
		return dto.DeleteStatus{}, err
	}
	if !isMember {
		return dto.DeleteStatus{}, errx.Forbidden
	}
	if err := s.familyRepo.DeletePlace(ctx, familyID, placeID); err != nil {
		return dto.DeleteStatus{}, err
	}
	return dto.DeleteStatus{Status: "deleted"}, nil
}
