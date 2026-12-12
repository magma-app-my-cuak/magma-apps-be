package contracts

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
)

type FamilyRepository interface {
	ListFamilies(context.Context, uuid.UUID) ([]dto.Family, error)
	GetFamilyMembers(context.Context, uuid.UUID, uuid.UUID, string) ([]dto.FamilyMember, error)
	CreateFamily(ctx context.Context, id uuid.UUID, name, inviteCode string, inviteExpiresAt time.Time, createdBy uuid.UUID) (dto.FamilyCreated, error)
	InsertFamilyMemberFromUser(ctx context.Context, familyID, userID uuid.UUID, role string) error
	GetFamilyByInviteCode(ctx context.Context, inviteCode string) (dto.FamilyLookup, error)
	FamilyExists(ctx context.Context, familyID uuid.UUID) (bool, error)
	IsFamilyMember(ctx context.Context, familyID, userID uuid.UUID) (bool, error)
	GetFamilyMemberRole(ctx context.Context, familyID, userID uuid.UUID) (string, error)
	GetFamilyDetail(ctx context.Context, familyID uuid.UUID) (dto.FamilyDetail, error)
	ListFamilyMembersSummary(ctx context.Context, familyID uuid.UUID) ([]dto.FamilyMemberSummary, error)
	LockFamilyMembers(ctx context.Context, familyID uuid.UUID) ([]dto.FamilyMemberLockRow, error)
	RotateInviteCode(ctx context.Context, familyID uuid.UUID, inviteCode string, inviteExpiresAt time.Time) (dto.InviteCode, error)
	UpdateMemberRole(ctx context.Context, familyID, userID uuid.UUID, role string) (dto.FamilyMemberRole, error)
	DeleteFamilyMember(ctx context.Context, familyID, userID uuid.UUID) error
	ListPlaces(ctx context.Context, familyID uuid.UUID) ([]dto.FamilyPlace, error)
	CreatePlace(ctx context.Context, place dto.FamilyPlace) (dto.FamilyPlace, error)
	GetPlace(ctx context.Context, familyID, placeID uuid.UUID) (dto.FamilyPlace, error)
	DeletePlace(ctx context.Context, familyID, placeID uuid.UUID) error
	GetPingActorContext(ctx context.Context, familyID, userID uuid.UUID) (dto.PingActorContext, error)
	CreatePing(ctx context.Context, id, familyID, senderID uuid.UUID, targetUserID *uuid.UUID, message *string) (dto.FamilyPing, error)
	EnqueueNotificationOutbox(ctx context.Context, id uuid.UUID, eventType string, familyID, actorUserID uuid.UUID, payload []byte) error
	ListTimelineRecords(ctx context.Context, familyID uuid.UUID, limit int) ([]dto.TimelineRecord, error)
}

type FamilyService interface {
	ListFamilies(context.Context, uuid.UUID) ([]dto.Family, error)
	GetFamilyMap(context.Context, uuid.UUID, uuid.UUID, string) ([]dto.FamilyMember, error)
	CreateFamily(ctx context.Context, userID uuid.UUID, req dto.CreateFamilyRequest) (dto.FamilyCreated, error)
	JoinFamily(ctx context.Context, userID uuid.UUID, req dto.JoinFamilyRequest) (dto.JoinFamilyResponse, error)
	GetFamily(ctx context.Context, userID, familyID uuid.UUID) (dto.FamilyDetail, error)
	RotateInvite(ctx context.Context, userID, familyID uuid.UUID) (dto.InviteCode, error)
	UpdateMemberRole(ctx context.Context, requesterID, familyID, targetUserID uuid.UUID, req dto.UpdateMemberRoleRequest) (dto.FamilyMemberRole, error)
	RemoveMember(ctx context.Context, requesterID, familyID, targetUserID uuid.UUID) (dto.DeleteStatus, error)
	ListPlaces(ctx context.Context, userID, familyID uuid.UUID) ([]dto.FamilyPlace, error)
	CreatePlace(ctx context.Context, userID, familyID uuid.UUID, req dto.CreatePlaceRequest) (dto.FamilyPlace, error)
	DeletePlace(ctx context.Context, userID, familyID, placeID uuid.UUID) (dto.DeleteStatus, error)
	CreatePing(ctx context.Context, userID, familyID uuid.UUID, req dto.CreatePingRequest) (dto.FamilyPing, error)
	GetTimeline(ctx context.Context, userID, familyID uuid.UUID, limit int) ([]dto.TimelineEvent, error)
}
