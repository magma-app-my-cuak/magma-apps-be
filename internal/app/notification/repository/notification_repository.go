package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

const (
	defaultOutboxClaimLimit = 20
	defaultLeaseDuration    = 30 * time.Second
)

func (r *notificationRepository) ClaimOutboxEvents(ctx context.Context, limit int, leaseDuration time.Duration) ([]entity.NotificationOutboxEvent, error) {
	if limit <= 0 {
		limit = defaultOutboxClaimLimit
	}
	if leaseDuration <= 0 {
		leaseDuration = defaultLeaseDuration
	}
	events := []entity.NotificationOutboxEvent{}
	err := r.dbGetter(ctx).SelectContext(ctx, &events, `WITH due AS (
		SELECT id
		FROM notification_outbox
		WHERE completed_at IS NULL AND lease_until <= now()
		ORDER BY lease_until ASC, id ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED
	)
	UPDATE notification_outbox o
	SET lease_until = now() + ($2::bigint * interval '1 millisecond')
	FROM due
	WHERE o.id = due.id
	RETURNING o.id, o.event_type, o.family_id, o.actor_user_id, o.payload::text AS payload_json, o.created_at`,
		limit, leaseDuration.Milliseconds())
	return events, err
}

func (r *notificationRepository) MarkOutboxPublished(ctx context.Context, id uuid.UUID) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `UPDATE notification_outbox
		SET published_at = COALESCE(published_at, now())
		WHERE id = $1`, id)
	return err
}

func (r *notificationRepository) ClaimOutboxForDelivery(ctx context.Context, id uuid.UUID, leaseDuration time.Duration) (entity.NotificationOutboxEvent, error) {
	if leaseDuration <= 0 {
		leaseDuration = 60 * time.Second
	}
	var event entity.NotificationOutboxEvent
	err := r.dbGetter(ctx).GetContext(ctx, &event, `UPDATE notification_outbox
		SET lease_until = now() + ($2::bigint * interval '1 millisecond')
		WHERE id = $1 AND completed_at IS NULL
		RETURNING id, event_type, family_id, actor_user_id, payload::text AS payload_json, created_at`,
		id, leaseDuration.Milliseconds())
	if err == nil {
		return event, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return entity.NotificationOutboxEvent{}, err
	}

	var completed bool
	checkErr := r.dbGetter(ctx).GetContext(ctx, &completed, `SELECT completed_at IS NOT NULL
		FROM notification_outbox
		WHERE id = $1`, id)
	if errors.Is(checkErr, sql.ErrNoRows) {
		return entity.NotificationOutboxEvent{}, errx.NotFound
	}
	if checkErr != nil {
		return entity.NotificationOutboxEvent{}, checkErr
	}
	return entity.NotificationOutboxEvent{}, nil
}

func (r *notificationRepository) MarkOutboxCompleted(ctx context.Context, id uuid.UUID) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `UPDATE notification_outbox
		SET completed_at = COALESCE(completed_at, now()), last_error = NULL
		WHERE id = $1`, id)
	return err
}

func (r *notificationRepository) RecordOutboxFailure(ctx context.Context, id uuid.UUID, lastError string, nextLease time.Time) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `UPDATE notification_outbox
		SET last_error = LEFT($2, 300), lease_until = $3
		WHERE id = $1 AND completed_at IS NULL`, id, lastError, nextLease.UTC())
	return err
}

func (r *notificationRepository) ListFamilyDeviceTargets(ctx context.Context, familyID, excludeUserID uuid.UUID, targetUserID *uuid.UUID) ([]entity.UserDeviceTarget, error) {
	targets := []entity.UserDeviceTarget{}
	err := r.dbGetter(ctx).SelectContext(ctx, &targets, `SELECT DISTINCT ud.id, ud.user_id, ud.fcm_token, ud.platform
		FROM user_devices ud
		JOIN family_members fm ON fm.user_id = ud.user_id
		WHERE fm.family_id = $1
		  AND ud.user_id <> $2
		  AND ($3::uuid IS NULL OR fm.user_id = $3)
		ORDER BY ud.id`, familyID, excludeUserID, targetUserID)
	return targets, err
}

func (r *notificationRepository) ListHazardDeviceTargets(ctx context.Context, lat, lng *float64, radiusMeters float64, broadcastAll bool) ([]entity.UserDeviceTarget, error) {
	latVal, lngVal := 0.0, 0.0
	if lat == nil || lng == nil {
		broadcastAll = true
	} else {
		latVal = *lat
		lngVal = *lng
	}
	if radiusMeters <= 0 {
		radiusMeters = 150000
	}
	targets := []entity.UserDeviceTarget{}
	err := r.dbGetter(ctx).SelectContext(ctx, &targets, `SELECT DISTINCT ud.id, ud.user_id, ud.fcm_token, ud.platform
		FROM user_devices ud
		WHERE $1::boolean
		   OR EXISTS (
			SELECT 1
			FROM member_last_location mll
			WHERE mll.user_id = ud.user_id
			  AND ST_DWithin(
				mll.point::geography,
				ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography,
				$4
			  )
		   )
		   OR EXISTS (
			SELECT 1
			FROM family_members fm
			JOIN family_places fp ON fp.family_id = fm.family_id
			WHERE fm.user_id = ud.user_id
			  AND ST_DWithin(
				fp.point::geography,
				ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography,
				GREATEST($4, fp.radius_m)
			  )
		   )
		ORDER BY ud.id`, broadcastAll, lngVal, latVal, radiusMeters)
	return targets, err
}

func (r *notificationRepository) DeleteUserDeviceByID(ctx context.Context, deviceID uuid.UUID) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `DELETE FROM user_devices WHERE id = $1`, deviceID)
	return err
}
