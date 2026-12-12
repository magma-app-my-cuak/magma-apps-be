package repository

import (
	"bytes"
	"context"
	"database/sql"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (r *safetyRepository) LockFamilyMember(ctx context.Context, userID, familyID uuid.UUID) error {
	var id uuid.UUID
	err := r.dbGetter(ctx).GetContext(ctx, &id, `SELECT user_id FROM family_members WHERE user_id = $1 AND family_id = $2 FOR SHARE`, userID, familyID)
	if errors.Is(err, sql.ErrNoRows) {
		return errx.Forbidden
	}
	return err
}

func (r *safetyRepository) LockResolvableSOS(ctx context.Context, userID, sosID uuid.UUID) error {
	var id uuid.UUID
	err := r.dbGetter(ctx).GetContext(ctx, &id, `SELECT s.id FROM sos_events s JOIN family_members m ON m.family_id = s.family_id
		WHERE s.id = $1 AND m.user_id = $2 AND m.role = 'coordinator' FOR UPDATE OF s FOR SHARE OF m`, sosID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return errx.NotFound
	}
	return err
}

func (r *safetyRepository) CreateCheckIn(ctx context.Context, id, familyID, userID uuid.UUID, req dto.CheckInRequest) (dto.SafetyEvent, error) {
	var event dto.SafetyEvent
	err := r.dbGetter(ctx).GetContext(ctx, &event, `INSERT INTO checkins (id, family_id, user_id, message, point, context_id)
		VALUES ($1,$2,$3,NULLIF($4,''),ST_SetSRID(ST_MakePoint($5,$6),4326),NULLIF($7,''))
		RETURNING id, family_id, user_id, created_at`, id, familyID, userID, req.Message, req.Lng, req.Lat, req.ContextID)
	return event, err
}

func (r *safetyRepository) CreateSOS(ctx context.Context, id, familyID, userID uuid.UUID, point dto.Point) (dto.SafetyEvent, bool, error) {
	var row struct {
		dto.SafetyEvent
		IsNew bool `db:"is_new"`
	}
	err := r.dbGetter(ctx).GetContext(ctx, &row, `INSERT INTO sos_events (id, family_id, user_id, point)
		VALUES ($1,$2,$3,ST_SetSRID(ST_MakePoint($4,$5),4326))
		ON CONFLICT (family_id, user_id) WHERE resolved_at IS NULL DO UPDATE SET resolved_at = NULL
		RETURNING id, family_id, user_id, created_at, resolved_at, (id = $1) AS is_new`, id, familyID, userID, point.Lng, point.Lat)
	return row.SafetyEvent, row.IsNew, err
}

func (r *safetyRepository) GetSOSActorContext(ctx context.Context, familyID, userID uuid.UUID) (dto.SOSActorContext, error) {
	var actorCtx dto.SOSActorContext
	err := r.dbGetter(ctx).GetContext(ctx, &actorCtx,
		`SELECT f.name AS family_name, u.display_name AS actor_name
		FROM family_members m
		JOIN families f ON f.id = m.family_id
		JOIN users u ON u.id = m.user_id
		WHERE m.family_id = $1 AND m.user_id = $2
		FOR SHARE OF m`,
		familyID, userID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return dto.SOSActorContext{}, errx.Forbidden
	}
	return actorCtx, err
}

func (r *safetyRepository) EnqueueNotificationOutbox(ctx context.Context, id uuid.UUID, eventType string, familyID, actorUserID uuid.UUID, payload []byte) error {
	query, args, err := sq.Insert("notification_outbox").
		Columns("id", "event_type", "family_id", "actor_user_id", "payload").
		Values(id, eventType, familyID, actorUserID, sq.Expr("?::jsonb", string(payload))).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return err
	}
	_, err = r.dbGetter(ctx).ExecContext(ctx, query, args...)
	return err
}

func (r *safetyRepository) ResolveSOS(ctx context.Context, sosID uuid.UUID) (dto.SafetyEvent, error) {
	var event dto.SafetyEvent
	err := r.dbGetter(ctx).GetContext(ctx, &event, `UPDATE sos_events SET resolved_at = COALESCE(resolved_at, clock_timestamp())
		WHERE id = $1 RETURNING id, family_id, user_id, created_at, resolved_at`, sosID)
	return event, err
}

func (r *safetyRepository) GetOrReserveMutation(ctx context.Context, userID uuid.UUID, operation, key string, requestHash []byte) ([]byte, error) {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `INSERT INTO mobile_mutations (user_id, operation, idempotency_key, request_hash)
		VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, userID, operation, key, requestHash)
	if err != nil {
		return nil, err
	}
	var mutation struct {
		RequestHash []byte         `db:"request_hash"`
		Response    sql.NullString `db:"response"`
	}
	err = r.dbGetter(ctx).GetContext(ctx, &mutation, `SELECT request_hash, response::text AS response FROM mobile_mutations
		WHERE user_id = $1 AND operation = $2 AND idempotency_key = $3 FOR UPDATE`, userID, operation, key)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(mutation.RequestHash, requestHash) {
		return nil, errx.Conflict
	}
	if !mutation.Response.Valid {
		return nil, nil
	}
	return []byte(mutation.Response.String), nil
}

func (r *safetyRepository) SaveMutationResponse(ctx context.Context, userID uuid.UUID, operation, key string, res []byte) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `UPDATE mobile_mutations SET response = $4::jsonb
		WHERE user_id = $1 AND operation = $2 AND idempotency_key = $3`, userID, operation, key, string(res))
	return err
}
