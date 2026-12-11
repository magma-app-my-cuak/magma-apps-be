package dto

import (
	"time"

	"github.com/google/uuid"
)

type Family struct {
	ID   uuid.UUID `json:"id" db:"id"`
	Name string    `json:"name" db:"name"`
	Role string    `json:"role" db:"role"`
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
