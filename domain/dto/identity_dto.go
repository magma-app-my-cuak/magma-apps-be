package dto

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type OptionalString struct {
	Set   bool
	Value *string
}

func NewOptionalString(value string) OptionalString {
	return OptionalString{Set: true, Value: &value}
}

func NullOptionalString() OptionalString {
	return OptionalString{Set: true}
}

func (o *OptionalString) UnmarshalJSON(data []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.Value = nil
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	o.Value = &value
	return nil
}

type UserProfile struct {
	ID               uuid.UUID `json:"id" db:"id"`
	DisplayName      string    `json:"display_name" db:"display_name"`
	PhoneE164        *string   `json:"phone_e164" db:"phone_e164"`
	EmergencyContact *string   `json:"emergency_contact" db:"emergency_contact"`
	SharingMode      string    `json:"sharing_mode" db:"sharing_mode"`
}

type UpdateProfileRequest struct {
	DisplayName      OptionalString `json:"display_name"`
	EmergencyContact OptionalString `json:"emergency_contact"`
	SharingMode      OptionalString `json:"sharing_mode"`
}

type ProfileUpdate struct {
	DisplayName         *string
	SetEmergencyContact bool
	EmergencyContact    *string
	SharingMode         *string
}

type RegisterDeviceRequest struct {
	Token    string `json:"token"`
	Platform string `json:"platform"`
}

type DeviceRegistration struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Platform  string    `json:"platform" db:"platform"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type MobileLoginRequest struct {
	IDToken   string `json:"id_token"`
	DemoToken string `json:"demo_token"`
}

type MobileSession struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type OperatorLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type Operator struct {
	ID        uuid.UUID `json:"id" db:"id"`
	Username  string    `json:"username" db:"username"`
	RegionIDs []string  `json:"region_ids" db:"-"`
}

type OperatorRegion struct {
	ID              string          `json:"id" db:"id"`
	ParentID        *string         `json:"parent_id" db:"parent_id"`
	Name            string          `json:"name" db:"name"`
	Level           string          `json:"level" db:"level"`
	Source          string          `json:"source" db:"source"`
	BoundaryVersion string          `json:"boundary_version" db:"boundary_version"`
	DataMode        string          `json:"data_mode" db:"data_mode"`
	BoundaryJSON    string          `json:"-" db:"boundary_json"`
	Boundary        json.RawMessage `json:"boundary" db:"-"`
}
