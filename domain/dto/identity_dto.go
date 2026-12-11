package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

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
