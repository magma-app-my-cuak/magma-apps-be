package dto

import (
	"time"

	"github.com/google/uuid"
)

type BroadcastPreviewRequest struct {
	Filter   MonitoringFilter `json:"filter"`
	Category string           `json:"category"`
	Message  string           `json:"message"`
}

type BroadcastPreviewResponse struct {
	ID            uuid.UUID      `json:"preview_id"`
	Mode          string         `json:"mode"`
	ExpiresAt     time.Time      `json:"expires_at"`
	Category      string         `json:"category"`
	Message       string         `json:"message"`
	Candidates    int            `json:"candidates"`
	FreshUsers    int            `json:"fresh_users"`
	EligibleUsers int            `json:"eligible_users"`
	UniqueNumbers int            `json:"unique_numbers"`
	MaskedNumbers []string       `json:"masked_numbers"`
	Exclusions    map[string]int `json:"exclusions"`
	Encoding      string         `json:"encoding"`
	Segments      int            `json:"segments_per_sms"`
}

type BroadcastConfirmRequest struct {
	PreviewID uuid.UUID `json:"preview_id"`
}

type BroadcastBatchResponse struct {
	ID         uuid.UUID                  `json:"batch_id"`
	PreviewID  uuid.UUID                  `json:"preview_id"`
	Mode       string                     `json:"mode"`
	Status     string                     `json:"status"`
	CreatedAt  time.Time                  `json:"created_at"`
	FinishedAt *time.Time                 `json:"finished_at"`
	Recipients []BroadcastRecipientResult `json:"recipients"`
}

type BroadcastRecipientResult struct {
	MaskedPhone string `json:"masked_phone"`
	Status      string `json:"status"`
}

type SendBroadcastJob struct {
	BatchID uuid.UUID `json:"batch_id"`
}
