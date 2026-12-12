package dto

import (
	"time"

	"github.com/google/uuid"
)

type Family struct {
	ID              uuid.UUID  `json:"id" db:"id"`
	Name            string     `json:"name" db:"name"`
	Role            string     `json:"role" db:"role"`
	InviteCode      string     `json:"invite_code" db:"invite_code"`
	InviteExpiresAt *time.Time `json:"invite_expires_at" db:"invite_expires_at"`
	MemberCount     int        `json:"member_count" db:"member_count"`
}

type FamilyMember struct {
	UserID            uuid.UUID  `json:"user_id" db:"user_id"`
	DisplayName       string     `json:"display_name" db:"display_name"`
	Role              string     `json:"role" db:"role"`
	Lat               *float64   `json:"lat,omitempty" db:"lat"`
	Lng               *float64   `json:"lng,omitempty" db:"lng"`
	RecordedAt        *time.Time `json:"recorded_at,omitempty" db:"recorded_at"`
	CheckInAt         *time.Time `json:"check_in_at,omitempty" db:"check_in_at"`
	SOSActive         bool       `json:"sos_active" db:"sos_active"`
	SafetyStatus      string     `json:"safety_status" db:"-"`
	LocationFreshness string     `json:"location_freshness" db:"-"`
}

type CreateFamilyRequest struct {
	Name string `json:"name"`
}

type FamilyCreated struct {
	ID              uuid.UUID  `json:"id" db:"id"`
	Name            string     `json:"name" db:"name"`
	Role            string     `json:"role" db:"role"`
	InviteCode      string     `json:"invite_code" db:"invite_code"`
	InviteExpiresAt *time.Time `json:"invite_expires_at" db:"invite_expires_at"`
}

type JoinFamilyRequest struct {
	InviteCode string `json:"invite_code"`
}

type JoinFamilyResponse struct {
	ID   uuid.UUID `json:"id" db:"id"`
	Name string    `json:"name" db:"name"`
	Role string    `json:"role" db:"role"`
}

type InviteCode struct {
	InviteCode      string    `json:"invite_code" db:"invite_code"`
	InviteExpiresAt time.Time `json:"invite_expires_at" db:"invite_expires_at"`
}

type FamilyMemberSummary struct {
	UserID      uuid.UUID `json:"user_id" db:"user_id"`
	DisplayName string    `json:"display_name" db:"display_name"`
	Role        string    `json:"role" db:"role"`
	SharingMode string    `json:"sharing_mode" db:"sharing_mode"`
	JoinedAt    time.Time `json:"joined_at" db:"joined_at"`
}

type FamilyDetail struct {
	ID              uuid.UUID             `json:"id" db:"id"`
	Name            string                `json:"name" db:"name"`
	InviteCode      string                `json:"invite_code" db:"invite_code"`
	InviteExpiresAt *time.Time            `json:"invite_expires_at" db:"invite_expires_at"`
	Members         []FamilyMemberSummary `json:"members" db:"-"`
}

type UpdateMemberRoleRequest struct {
	Role string `json:"role"`
}

type FamilyMemberRole struct {
	FamilyID uuid.UUID `json:"family_id" db:"family_id"`
	UserID   uuid.UUID `json:"user_id" db:"user_id"`
	Role     string    `json:"role" db:"role"`
}

type DeleteStatus struct {
	Status string `json:"status"`
}

type FamilyPlace struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	FamilyID  uuid.UUID  `json:"family_id" db:"family_id"`
	Name      string     `json:"name" db:"name"`
	Category  string     `json:"category" db:"category"`
	Address   *string    `json:"address" db:"address"`
	Lat       float64    `json:"lat" db:"lat"`
	Lng       float64    `json:"lng" db:"lng"`
	RadiusM   float64    `json:"radius_m" db:"radius_m"`
	CreatedBy *uuid.UUID `json:"created_by" db:"created_by"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
}

type CreatePlaceRequest struct {
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Address  *string  `json:"address"`
	Lat      *float64 `json:"lat"`
	Lng      *float64 `json:"lng"`
	RadiusM  *float64 `json:"radius_m"`
}

type CreatePingRequest struct {
	TargetUserID *uuid.UUID `json:"target_user_id"`
	Message      *string    `json:"message"`
}

type FamilyPing struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	FamilyID     uuid.UUID  `json:"family_id" db:"family_id"`
	SenderID     uuid.UUID  `json:"sender_id" db:"sender_id"`
	TargetUserID *uuid.UUID `json:"target_user_id" db:"target_user_id"`
	Message      *string    `json:"message" db:"message"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at"`
}

type TimelineEvent struct {
	ID          uuid.UUID      `json:"id" db:"id"`
	Type        string         `json:"type" db:"type"`
	ActorUserID *uuid.UUID     `json:"actor_user_id" db:"actor_user_id"`
	ActorName   string         `json:"actor_name" db:"actor_name"`
	Summary     string         `json:"summary" db:"summary"`
	CreatedAt   time.Time      `json:"created_at" db:"created_at"`
	Metadata    map[string]any `json:"metadata" db:"-"`
}

// Internal query/transfer records used between repository and service.

type FamilyLookup struct {
	ID              uuid.UUID  `db:"id"`
	Name            string     `db:"name"`
	InviteCode      string     `db:"invite_code"`
	InviteExpiresAt *time.Time `db:"invite_expires_at"`
}

type FamilyMemberLockRow struct {
	UserID uuid.UUID `db:"user_id"`
	Role   string    `db:"role"`
}

type PingActorContext struct {
	FamilyName string `db:"family_name"`
	ActorName  string `db:"actor_name"`
}

type TimelineRecord struct {
	ID            uuid.UUID  `db:"id"`
	Type          string     `db:"type"`
	ActorUserID   *uuid.UUID `db:"actor_user_id"`
	ActorName     string     `db:"actor_name"`
	Message       *string    `db:"message"`
	PlaceName     *string    `db:"place_name"`
	PlaceCategory *string    `db:"place_category"`
	TargetUserID  *uuid.UUID `db:"target_user_id"`
	TargetName    *string    `db:"target_name"`
	SubjectUserID *uuid.UUID `db:"subject_user_id"`
	SubjectName   *string    `db:"subject_name"`
	Lat           *float64   `db:"lat"`
	Lng           *float64   `db:"lng"`
	CreatedAt     time.Time  `db:"created_at"`
}
