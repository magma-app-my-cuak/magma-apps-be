package entity

import (
	"time"

	"github.com/google/uuid"
)

type MonitoringRow struct {
	UserID     uuid.UUID `db:"user_id"`
	Name       string    `db:"display_name"`
	DistrictID string    `db:"district_id"`
	Lat        float64   `db:"lat"`
	Lng        float64   `db:"lng"`
	RecordedAt time.Time `db:"recorded_at"`
	Safety     string    `db:"safety_status"`
	FamilyID   uuid.UUID `db:"family_id"`
	FamilyName string    `db:"family_name"`
	Phone      *string   `db:"phone_e164"`
	AllowSMS   bool      `db:"allow_sms"`
	Complete   bool      `db:"complete"`
}
