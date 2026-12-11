package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (r *locationRepository) LockUser(ctx context.Context, userID uuid.UUID) error {
	var id uuid.UUID
	err := r.dbGetter(ctx).GetContext(ctx, &id, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return errx.Unauthorized
	}
	return err
}

func (r *locationRepository) InsertLocation(ctx context.Context, userID uuid.UUID, sample dto.LocationSample) (bool, error) {
	var inserted bool
	err := r.dbGetter(ctx).GetContext(ctx, &inserted, `WITH inserted AS (
		INSERT INTO locations (user_id, client_event_id, point, accuracy_m, battery_pct, recorded_at)
		VALUES ($1,$2,ST_SetSRID(ST_MakePoint($3,$4),4326),$5,$6,$7)
		ON CONFLICT (user_id, client_event_id) DO NOTHING
		RETURNING user_id, client_event_id, point, accuracy_m, battery_pct, recorded_at, received_at
	), latest AS (
		INSERT INTO member_last_location (user_id, client_event_id, point, accuracy_m, battery_pct, recorded_at, received_at)
		SELECT user_id, client_event_id, point, accuracy_m, battery_pct, recorded_at, received_at FROM inserted WHERE true
		ON CONFLICT (user_id) DO UPDATE SET client_event_id = EXCLUDED.client_event_id, point = EXCLUDED.point,
			accuracy_m = EXCLUDED.accuracy_m, battery_pct = EXCLUDED.battery_pct,
			recorded_at = EXCLUDED.recorded_at, received_at = EXCLUDED.received_at
		WHERE (EXCLUDED.recorded_at, EXCLUDED.client_event_id) > (member_last_location.recorded_at, member_last_location.client_event_id)
	) SELECT EXISTS (SELECT 1 FROM inserted)`, userID, sample.ClientEventID, sample.Lng, sample.Lat, sample.AccuracyM, sample.BatteryPct, sample.RecordedAt)
	return inserted, err
}

func (r *locationRepository) DeleteLocationHistoryBefore(ctx context.Context, cutoff time.Time) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `DELETE FROM locations WHERE recorded_at < $1`, cutoff)
	return err
}

func (r *locationRepository) GetLatestLocation(ctx context.Context, userID uuid.UUID) (*dto.LatestLocation, error) {
	var latest dto.LatestLocation
	err := r.dbGetter(ctx).GetContext(ctx, &latest, `SELECT client_event_id, recorded_at FROM member_last_location WHERE user_id = $1`, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	latest.RecordedAt = latest.RecordedAt.UTC()
	return &latest, nil
}
