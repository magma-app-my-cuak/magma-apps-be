package service

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/family/validate"
)

func (s *familyService) ListFamilies(ctx context.Context, userID uuid.UUID) ([]dto.Family, error) {
	families, err := s.familyRepo.ListFamilies(ctx, userID)
	if err != nil {
		return nil, err
	}
	if families == nil {
		families = []dto.Family{}
	}
	for i := range families {
		families[i].InviteExpiresAt = toUTCPtr(families[i].InviteExpiresAt)
	}
	return families, nil
}

func (s *familyService) GetFamilyMap(ctx context.Context, userID, familyID uuid.UUID, contextID string) ([]dto.FamilyMember, error) {
	if len(contextID) > 128 {
		return nil, errx.Invalid("context_id is too long")
	}
	members, err := s.familyRepo.GetFamilyMembers(ctx, userID, familyID, contextID)
	if err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return nil, errx.Forbidden
	}
	now := time.Now().UTC()
	for index := range members {
		member := &members[index]
		member.SafetyStatus = "unconfirmed"
		if member.SOSActive {
			member.SafetyStatus = "sos"
		} else if member.CheckInAt != nil && member.CheckInAt.Add(6*time.Hour).After(now) {
			member.SafetyStatus = "safe"
		}
		if member.CheckInAt != nil {
			checkInAt := member.CheckInAt.UTC()
			member.CheckInAt = &checkInAt
		}
		member.LocationFreshness = "unknown"
		if member.RecordedAt != nil {
			recordedAt := member.RecordedAt.UTC()
			member.RecordedAt = &recordedAt
			member.LocationFreshness = "fresh"
			if recordedAt.Before(now.Add(-30 * time.Minute)) {
				member.LocationFreshness = "stale"
			}
		}
	}
	return members, nil
}

func (s *familyService) CreateFamily(ctx context.Context, userID uuid.UUID, req dto.CreateFamilyRequest) (dto.FamilyCreated, error) {
	name, ok := validate.TrimmedRuneRange(req.Name, 1, 100)
	if !ok {
		return dto.FamilyCreated{}, errx.Invalid("family name must be between 1 and 100 characters")
	}
	var created dto.FamilyCreated
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		for attempt := 0; attempt < maxInviteCodeAttempts; attempt++ {
			code, err := generateInviteCode()
			if err != nil {
				return err
			}
			expiresAt := time.Now().UTC().Add(inviteCodeTTL)
			res, err := s.familyRepo.CreateFamily(txCtx, uuid.New(), name, code, expiresAt, userID)
			if err == nil {
				created = res
				break
			}
			if !isUniqueViolation(err) || attempt == maxInviteCodeAttempts-1 {
				return err
			}
		}
		if err := s.familyRepo.InsertFamilyMemberFromUser(txCtx, created.ID, userID, "coordinator"); err != nil {
			return err
		}
		created.Role = "coordinator"
		created.InviteExpiresAt = toUTCPtr(created.InviteExpiresAt)
		return nil
	})
	return created, err
}

func (s *familyService) JoinFamily(ctx context.Context, userID uuid.UUID, req dto.JoinFamilyRequest) (dto.JoinFamilyResponse, error) {
	code, ok := validate.NormalizeInviteCode(req.InviteCode)
	if !ok {
		return dto.JoinFamilyResponse{}, errx.Invalid("invite_code must be between 4 and 16 non-whitespace characters")
	}
	var joined dto.JoinFamilyResponse
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		family, err := s.familyRepo.GetFamilyByInviteCode(txCtx, code)
		if err != nil {
			return err
		}
		if family.InviteExpiresAt != nil && !family.InviteExpiresAt.After(time.Now().UTC()) {
			return fiber.ErrConflict
		}
		isMember, err := s.familyRepo.IsFamilyMember(txCtx, family.ID, userID)
		if err != nil {
			return err
		}
		if isMember {
			return fiber.ErrConflict
		}
		if err := s.familyRepo.InsertFamilyMemberFromUser(txCtx, family.ID, userID, "member"); err != nil {
			return err
		}
		joined = dto.JoinFamilyResponse{
			ID:   family.ID,
			Name: family.Name,
			Role: "member",
		}
		return nil
	})
	return joined, err
}

func (s *familyService) GetFamily(ctx context.Context, userID, familyID uuid.UUID) (dto.FamilyDetail, error) {
	detail, err := s.familyRepo.GetFamilyDetail(ctx, familyID)
	if err != nil {
		return dto.FamilyDetail{}, err
	}
	isMember, err := s.familyRepo.IsFamilyMember(ctx, familyID, userID)
	if err != nil {
		return dto.FamilyDetail{}, err
	}
	if !isMember {
		return dto.FamilyDetail{}, errx.Forbidden
	}
	members, err := s.familyRepo.ListFamilyMembersSummary(ctx, familyID)
	if err != nil {
		return dto.FamilyDetail{}, err
	}
	if members == nil {
		members = []dto.FamilyMemberSummary{}
	}
	for i := range members {
		members[i].JoinedAt = members[i].JoinedAt.UTC()
	}
	detail.InviteExpiresAt = toUTCPtr(detail.InviteExpiresAt)
	detail.Members = members
	return detail, nil
}

func (s *familyService) RotateInvite(ctx context.Context, userID, familyID uuid.UUID) (dto.InviteCode, error) {
	var rotated dto.InviteCode
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		exists, err := s.familyRepo.FamilyExists(txCtx, familyID)
		if err != nil {
			return err
		}
		if !exists {
			return errx.NotFound
		}
		role, err := s.familyRepo.GetFamilyMemberRole(txCtx, familyID, userID)
		if err != nil {
			return err
		}
		if role != "coordinator" {
			return errx.Forbidden
		}
		for attempt := 0; attempt < maxInviteCodeAttempts; attempt++ {
			code, err := generateInviteCode()
			if err != nil {
				return err
			}
			expiresAt := time.Now().UTC().Add(inviteCodeTTL)
			res, err := s.familyRepo.RotateInviteCode(txCtx, familyID, code, expiresAt)
			if err == nil {
				res.InviteExpiresAt = res.InviteExpiresAt.UTC()
				rotated = res
				return nil
			}
			if !isUniqueViolation(err) || attempt == maxInviteCodeAttempts-1 {
				return err
			}
		}
		return nil
	})
	return rotated, err
}

func (s *familyService) UpdateMemberRole(ctx context.Context, requesterID, familyID, targetUserID uuid.UUID, req dto.UpdateMemberRoleRequest) (dto.FamilyMemberRole, error) {
	if !validate.ValidFamilyRole(req.Role) {
		return dto.FamilyMemberRole{}, errx.Invalid("role must be coordinator or member")
	}
	var updated dto.FamilyMemberRole
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		exists, err := s.familyRepo.FamilyExists(txCtx, familyID)
		if err != nil {
			return err
		}
		if !exists {
			return errx.NotFound
		}
		rows, err := s.familyRepo.LockFamilyMembers(txCtx, familyID)
		if err != nil {
			return err
		}
		requesterRole, targetRole, targetFound, coordinatorCount := inspectFamilyMembers(rows, requesterID, targetUserID)
		if requesterRole != "coordinator" {
			return errx.Forbidden
		}
		if !targetFound {
			return errx.NotFound
		}
		if targetRole == "coordinator" && req.Role == "member" && coordinatorCount <= 1 {
			return fiber.ErrConflict
		}
		res, err := s.familyRepo.UpdateMemberRole(txCtx, familyID, targetUserID, req.Role)
		if err != nil {
			return err
		}
		updated = res
		return nil
	})
	return updated, err
}

func (s *familyService) RemoveMember(ctx context.Context, requesterID, familyID, targetUserID uuid.UUID) (dto.DeleteStatus, error) {
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context) error {
		exists, err := s.familyRepo.FamilyExists(txCtx, familyID)
		if err != nil {
			return err
		}
		if !exists {
			return errx.NotFound
		}
		rows, err := s.familyRepo.LockFamilyMembers(txCtx, familyID)
		if err != nil {
			return err
		}
		requesterRole, targetRole, targetFound, coordinatorCount := inspectFamilyMembers(rows, requesterID, targetUserID)
		if requesterRole == "" {
			return errx.Forbidden
		}
		if requesterID != targetUserID && requesterRole != "coordinator" {
			return errx.Forbidden
		}
		if !targetFound {
			return errx.NotFound
		}
		if targetRole == "coordinator" && coordinatorCount <= 1 {
			return fiber.ErrConflict
		}
		return s.familyRepo.DeleteFamilyMember(txCtx, familyID, targetUserID)
	})
	if err != nil {
		return dto.DeleteStatus{}, err
	}
	return dto.DeleteStatus{Status: "deleted"}, nil
}

func inspectFamilyMembers(rows []dto.FamilyMemberLockRow, requesterID, targetUserID uuid.UUID) (requesterRole, targetRole string, targetFound bool, coordinatorCount int) {
	for _, row := range rows {
		if row.Role == "coordinator" {
			coordinatorCount++
		}
		if row.UserID == requesterID {
			requesterRole = row.Role
		}
		if row.UserID == targetUserID {
			targetFound = true
			targetRole = row.Role
		}
	}
	return requesterRole, targetRole, targetFound, coordinatorCount
}
