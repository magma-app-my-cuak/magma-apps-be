package entity

import (
	"time"

	"github.com/google/uuid"
)

type NotificationOutboxEvent struct {
	ID          uuid.UUID  `db:"id"`
	EventType   string     `db:"event_type"`
	FamilyID    *uuid.UUID `db:"family_id"`
	ActorUserID *uuid.UUID `db:"actor_user_id"`
	PayloadJSON string     `db:"payload_json"`
	CreatedAt   time.Time  `db:"created_at"`
}

type UserDeviceTarget struct {
	ID       uuid.UUID `db:"id"`
	UserID   uuid.UUID `db:"user_id"`
	FCMToken string    `db:"fcm_token"`
	Platform string    `db:"platform"`
}
