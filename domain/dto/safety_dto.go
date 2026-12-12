package dto

import (
	"time"

	"github.com/google/uuid"
)

type CheckInRequest struct {
	Point
	Message   string `json:"message"`
	ContextID string `json:"context_id"`
}

type SafetyEvent struct {
	ID         uuid.UUID  `json:"id" db:"id"`
	FamilyID   uuid.UUID  `json:"family_id" db:"family_id"`
	UserID     uuid.UUID  `json:"user_id" db:"user_id"`
	CreatedAt  time.Time  `json:"created_at" db:"created_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty" db:"resolved_at"`
}

type SOSActorContext struct {
	FamilyName string `db:"family_name"`
	ActorName  string `db:"actor_name"`
}
