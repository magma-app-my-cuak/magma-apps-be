package dto

import (
	"time"

	"github.com/google/uuid"
)

type MonitoringFilter struct {
	CityID     string   `json:"city_id,omitempty" query:"city_id"`
	DistrictID string   `json:"district_id,omitempty" query:"district_id"`
	CenterLat  *float64 `json:"center_lat,omitempty" query:"center_lat"`
	CenterLng  *float64 `json:"center_lng,omitempty" query:"center_lng"`
	RadiusM    *float64 `json:"radius_m,omitempty" query:"radius_m"`
	ContextID  string   `json:"context_id,omitempty" query:"context_id"`
}

type MonitoringMember struct {
	ID         uuid.UUID `json:"user_id"`
	Name       string    `json:"display_name"`
	DistrictID string    `json:"district_id"`
	Lat        float64   `json:"lat"`
	Lng        float64   `json:"lng"`
	RecordedAt time.Time `json:"recorded_at"`
	Safety     string    `json:"safety_status"`
	Freshness  string    `json:"location_freshness"`
	Exposure   string    `json:"hazard_exposure"`
	Phone      *string   `json:"-"`
	AllowSMS   bool      `json:"-"`
}

type MonitoringCounts struct {
	Users       int `json:"users"`
	Families    int `json:"families"`
	Safe        int `json:"safe"`
	SOS         int `json:"sos"`
	Unconfirmed int `json:"unconfirmed"`
	Stale       int `json:"gps_stale"`
}

type MonitoringFamily struct {
	ID             uuid.UUID          `json:"id"`
	Name           string             `json:"name"`
	Complete       bool               `json:"coverage_complete"`
	Safety         string             `json:"safety_status"`
	Members        []MonitoringMember `json:"members,omitempty"`
	VisibleMembers int                `json:"visible_members"`
}

type MonitoringSnapshot struct {
	AsOf            time.Time                    `json:"as_of"`
	Cutoff          time.Time                    `json:"freshness_cutoff"`
	Filter          MonitoringFilter             `json:"filter"`
	KPI             MonitoringCounts             `json:"kpi"`
	Districts       map[string]*MonitoringCounts `json:"districts"`
	LocationUnknown *int                         `json:"location_unknown"`
	Families        []MonitoringFamily           `json:"-"`
	Members         []MonitoringMember           `json:"-"`
}

type MonitoringDashboard struct {
	MonitoringSnapshot
	Sources []HazardFeed `json:"hazard_sources"`
}

// MonitoringBounds uses longitude, latitude order: west, south, east, north.
type MonitoringBounds [4]float64

func (b MonitoringBounds) Contains(lat, lng float64) bool {
	return lng >= b[0] && lat >= b[1] && lng <= b[2] && lat <= b[3]
}

type MonitoringFamilyPage struct {
	Families   []MonitoringFamily `json:"families"`
	NextCursor *string            `json:"next_cursor"`
	AsOf       time.Time          `json:"as_of"`
}

type MonitoringMap struct {
	AsOf              time.Time                   `json:"as_of"`
	Filter            MonitoringFilter            `json:"filter"`
	KPI               MonitoringCounts            `json:"kpi"`
	Regions           []OperatorRegion            `json:"regions"`
	VisibleByDistrict map[string]int              `json:"visible_by_district"`
	HazardFeeds       []HazardFeed                `json:"hazard_feeds"`
	Members           MonitoringFeatureCollection `json:"members"`
}

type MonitoringFeatureCollection struct {
	Type     string              `json:"type"`
	Features []MonitoringFeature `json:"features"`
}

type MonitoringFeature struct {
	Type       string           `json:"type"`
	Geometry   MonitoringPoint  `json:"geometry"`
	Properties MonitoringMarker `json:"properties"`
}

type MonitoringPoint struct {
	Type        string     `json:"type"`
	Coordinates [2]float64 `json:"coordinates"`
}

type MonitoringMarker struct {
	UserID    uuid.UUID `json:"user_id"`
	Safety    string    `json:"safety_status"`
	Freshness string    `json:"location_freshness"`
	Exposure  string    `json:"hazard_exposure"`
}
