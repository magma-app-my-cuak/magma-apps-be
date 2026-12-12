package dto

import "github.com/google/uuid"

type PushMessage struct {
	Token     string
	Title     string
	Body      string
	Data      map[string]string
	ChannelID string
}

type SendNotificationJob struct {
	OutboxID uuid.UUID `json:"outbox_id"`
}

type SOSStartedOutboxPayload struct {
	SOSID       uuid.UUID `json:"sos_id"`
	FamilyID    uuid.UUID `json:"family_id"`
	FamilyName  string    `json:"family_name"`
	ActorUserID uuid.UUID `json:"actor_user_id"`
	ActorName   string    `json:"actor_name"`
	Note        string    `json:"note"`
}

type FamilyPingOutboxPayload struct {
	PingID       uuid.UUID  `json:"ping_id"`
	FamilyID     uuid.UUID  `json:"family_id"`
	FamilyName   string     `json:"family_name"`
	ActorUserID  uuid.UUID  `json:"actor_user_id"`
	ActorName    string     `json:"actor_name"`
	TargetUserID *uuid.UUID `json:"target_user_id"`
	Message      string     `json:"message"`
}

type MagmaHazardOutboxPayload struct {
	HazardType string   `json:"hazard_type"`
	SourceID   string   `json:"source_id"`
	Title      string   `json:"title"`
	Severity   string   `json:"severity"`
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
}
