package service

import "github.com/magma-apps/magma-apps-be/domain/contracts"

type familyService struct{ familyRepo contracts.FamilyRepository }

func NewFamilyService(familyRepo contracts.FamilyRepository) contracts.FamilyService {
	return &familyService{familyRepo: familyRepo}
}
