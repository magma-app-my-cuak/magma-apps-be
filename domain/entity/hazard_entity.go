package entity

import (
	"time"
)

type HazardSnapshot struct {
	Feed      string    `db:"feed"`
	Mode      string    `db:"data_mode"`
	FetchedAt time.Time `db:"fetched_at"`
	ItemsJSON string    `db:"items_json"`
}
