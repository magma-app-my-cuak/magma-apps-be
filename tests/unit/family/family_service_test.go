package family_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/family/service"
)

type familyRepositoryStub struct {
	contracts.FamilyRepository
	userID  uuid.UUID
	members []dto.FamilyMember
}

func (r familyRepositoryStub) GetFamilyMembers(_ context.Context, userID, _ uuid.UUID, _ string) ([]dto.FamilyMember, error) {
	if userID != r.userID {
		return nil, nil
	}
	return r.members, nil
}

func TestFamilyMapChecksMembershipAndSOSTakesPriority(t *testing.T) {
	userID, familyID := uuid.New(), uuid.New()
	checkInAt := time.Now().Add(-time.Hour)
	recordedAt := time.Now().Add(-2 * time.Hour)
	familyService := service.NewFamilyService(familyRepositoryStub{userID: userID, members: []dto.FamilyMember{
		{UserID: userID, SOSActive: true, CheckInAt: &checkInAt, RecordedAt: &recordedAt},
	}})
	members, err := familyService.GetFamilyMap(t.Context(), userID, familyID, "")
	if err != nil || len(members) != 1 || members[0].SafetyStatus != "sos" || members[0].LocationFreshness != "stale" {
		t.Fatalf("unexpected family member state: %v, %v", members, err)
	}
	if _, err := familyService.GetFamilyMap(t.Context(), uuid.New(), familyID, ""); !errors.Is(err, errx.Forbidden) {
		t.Fatalf("expected forbidden outside the family, got %v", err)
	}
}
