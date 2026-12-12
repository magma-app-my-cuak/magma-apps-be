package dto

import "time"

type Hazard struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Lat        *float64   `json:"lat"`
	Lng        *float64   `json:"lng"`
	Level      *int       `json:"level,omitempty"`
	Magnitude  *float64   `json:"magnitude,omitempty"`
	Tsunami    *bool      `json:"tsunami"`
	OccurredAt *time.Time `json:"occurred_at,omitempty"`
}

type HazardFeed struct {
	Feed      string     `json:"feed"`
	Source    string     `json:"source"`
	Mode      string     `json:"data_mode"`
	Status    string     `json:"status"`
	Stale     bool       `json:"stale"`
	FetchedAt *time.Time `json:"fetched_at"`
	Coverage  string     `json:"coverage"`
	Items     []Hazard   `json:"items,omitempty"`
}
