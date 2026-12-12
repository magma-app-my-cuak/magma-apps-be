package magma

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/magma-apps/magma-apps-be/domain/dto"
)

func (c *Client) FetchHazardFeed(ctx context.Context, feed string) ([]dto.Hazard, json.RawMessage, error) {
	raw, err := c.fetch(ctx, feed)
	if err != nil {
		return nil, nil, err
	}
	items, err := normalize(feed, raw)
	if err != nil {
		return nil, nil, err
	}
	return items, raw, nil
}

func normalize(feed string, raw json.RawMessage) ([]dto.Hazard, error) {
	items := []dto.Hazard{}
	if feed == "volcanoes" {
		var records []struct {
			ID    string   `json:"ga_code"`
			Name  string   `json:"ga_nama_gapi"`
			Lat   *float64 `json:"ga_lat_gapi"`
			Lng   *float64 `json:"ga_lon_gapi"`
			Level *int     `json:"ga_status"`
		}
		if err := json.Unmarshal(raw, &records); err != nil || len(records) == 0 {
			return nil, errors.New("invalid MAGMA volcano records")
		}
		seen := map[string]bool{}
		for _, r := range records {
			if r.ID == "" || r.Name == "" || seen[r.ID] || !coordinates(r.Lat, r.Lng) {
				return nil, errors.New("invalid MAGMA volcano record")
			}
			seen[r.ID] = true
			items = append(items, dto.Hazard{ID: r.ID, Title: r.Name, Lat: r.Lat, Lng: r.Lng, Level: r.Level})
		}
		return items, nil
	}
	var envelope struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.Success {
		return nil, errors.New("invalid MAGMA event envelope")
	}
	data := envelope.Data
	switch feed {
	case "earthquakes":
	case "ground-movements":
		var report struct {
			Report json.RawMessage `json:"laporan"`
		}
		if err := json.Unmarshal(data, &report); err != nil {
			return nil, errors.New("invalid MAGMA ground movement report")
		}
		data = report.Report
	default:
		return nil, errors.New("unknown MAGMA feed")
	}
	var event struct {
		ID            string   `json:"id"`
		Title         string   `json:"judul"`
		Lat           *float64 `json:"latitude"`
		Lng           *float64 `json:"longitude"`
		Magnitude     *float64 `json:"magnitude"`
		Tsunami       *bool    `json:"berpotensi_tsunami"`
		LocalDateTime string   `json:"local_datetime"`
		ISODateTime   string   `json:"iso_datetime"`
		TimeZone      string   `json:"time_zone"`
	}
	if err := json.Unmarshal(data, &event); err != nil || event.ID == "" || event.Title == "" {
		return nil, errors.New("invalid MAGMA event")
	}
	item := dto.Hazard{ID: event.ID, Title: event.Title, Magnitude: event.Magnitude, Tsunami: event.Tsunami}
	if coordinates(event.Lat, event.Lng) {
		item.Lat, item.Lng = event.Lat, event.Lng
	}
	if event.ISODateTime != "" {
		at, err := time.Parse(time.RFC3339, event.ISODateTime)
		if err != nil {
			return nil, fmt.Errorf("invalid MAGMA event timestamp")
		}
		utc := at.UTC()
		item.OccurredAt = &utc
	} else if offset, ok := map[string]int{"WIB": 7, "WITA": 8, "WIT": 9}[event.TimeZone]; ok && event.LocalDateTime != "" {
		at, err := time.ParseInLocation("2006-01-02 15:04:05", event.LocalDateTime, time.FixedZone(event.TimeZone, offset*3600))
		if err != nil {
			return nil, errors.New("invalid MAGMA local timestamp")
		}
		utc := at.UTC()
		item.OccurredAt = &utc
	}
	return append(items, item), nil
}

func coordinates(lat, lng *float64) bool {
	return lat != nil && lng != nil && *lat >= -90 && *lat <= 90 && *lng >= -180 && *lng <= 180
}
