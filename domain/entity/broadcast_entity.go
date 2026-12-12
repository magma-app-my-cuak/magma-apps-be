package entity

import (
	"time"

	"github.com/google/uuid"
)

type BroadcastPreview struct {
	ID            uuid.UUID
	OperatorID    uuid.UUID
	FilterJSON    string    `db:"scope_filter"`
	Message       string    `db:"message"`
	Category      string    `db:"category"`
	SelectionHash []byte    `db:"selection_hash"`
	ExpiresAt     time.Time `db:"expires_at"`
}

type BroadcastBatch struct {
	ID         uuid.UUID  `db:"id"`
	PreviewID  uuid.UUID  `db:"preview_id"`
	OperatorID uuid.UUID  `db:"operator_id"`
	Status     string     `db:"status"`
	CreatedAt  time.Time  `db:"created_at"`
	FinishedAt *time.Time `db:"finished_at"`
}

type BroadcastRecipient struct {
	PhoneHash         string `db:"phone_hash"`
	MaskedPhone       string `db:"masked_phone"`
	ApprovedUsersJSON string `db:"approved_users"`
	Status            string `db:"status"`
}

type BroadcastOutboxEvent struct {
	ID      uuid.UUID `db:"id"`
	BatchID uuid.UUID `db:"batch_id"`
}
