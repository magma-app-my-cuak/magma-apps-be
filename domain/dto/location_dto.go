package dto

import (
	"math"
	"time"

	"github.com/google/uuid"
)

type Point struct {
	Lat *float64 `json:"lat" db:"lat"`
	Lng *float64 `json:"lng" db:"lng"`
}

func (p Point) Valid() bool {
	return p.Lat != nil && p.Lng != nil && !math.IsNaN(*p.Lat) && !math.IsNaN(*p.Lng) &&
		*p.Lat >= -90 && *p.Lat <= 90 && *p.Lng >= -180 && *p.Lng <= 180
}

type LocationSample struct {
	Point
	ClientEventID uuid.UUID `json:"client_event_id"`
	AccuracyM     *float64  `json:"accuracy_m"`
	BatteryPct    *int      `json:"battery_pct"`
	RecordedAt    time.Time `json:"recorded_at"`
}

type StoreLocationsRequest struct {
	LocationSample
	Locations []LocationSample `json:"locations"`
}

type LocationResult struct {
	ClientEventID uuid.UUID `json:"client_event_id"`
	Status        string    `json:"status"`
	Reason        string    `json:"reason,omitempty"`
}

type LatestLocation struct {
	ClientEventID uuid.UUID `json:"client_event_id" db:"client_event_id"`
	RecordedAt    time.Time `json:"recorded_at" db:"recorded_at"`
}

type StoreLocationsResponse struct {
	Results []LocationResult `json:"results"`
	Latest  *LatestLocation  `json:"latest"`
}
