package repository

import (
	"context"
	"database/sql"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (r *familyRepository) ListPlaces(ctx context.Context, familyID uuid.UUID) ([]dto.FamilyPlace, error) {
	query, args, err := sq.Select(
		"id",
		"family_id",
		"name",
		"category",
		"address",
		"ST_Y(point) AS lat",
		"ST_X(point) AS lng",
		"radius_m",
		"created_by",
		"created_at",
	).
		From("family_places").
		Where(sq.Eq{"family_id": familyID}).
		OrderBy("created_at DESC", "id DESC").
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return nil, err
	}
	places := []dto.FamilyPlace{}
	err = r.dbGetter(ctx).SelectContext(ctx, &places, query, args...)
	return places, err
}

func (r *familyRepository) CreatePlace(ctx context.Context, place dto.FamilyPlace) (dto.FamilyPlace, error) {
	var created dto.FamilyPlace
	err := r.dbGetter(ctx).GetContext(ctx, &created,
		`INSERT INTO family_places (id, family_id, created_by, name, category, address, point, radius_m)
		VALUES ($1, $2, $3, $4, $5, $6, ST_SetSRID(ST_MakePoint($7, $8), 4326), $9)
		RETURNING id, family_id, name, category, address, ST_Y(point) AS lat, ST_X(point) AS lng, radius_m, created_by, created_at`,
		place.ID, place.FamilyID, place.CreatedBy, place.Name, place.Category, place.Address, place.Lng, place.Lat, place.RadiusM,
	)
	return created, err
}

func (r *familyRepository) GetPlace(ctx context.Context, familyID, placeID uuid.UUID) (dto.FamilyPlace, error) {
	query, args, err := sq.Select(
		"id",
		"family_id",
		"name",
		"category",
		"address",
		"ST_Y(point) AS lat",
		"ST_X(point) AS lng",
		"radius_m",
		"created_by",
		"created_at",
	).
		From("family_places").
		Where(sq.Eq{"id": placeID, "family_id": familyID}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return dto.FamilyPlace{}, err
	}
	var place dto.FamilyPlace
	err = r.dbGetter(ctx).GetContext(ctx, &place, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return dto.FamilyPlace{}, errx.NotFound
	}
	return place, err
}

func (r *familyRepository) DeletePlace(ctx context.Context, familyID, placeID uuid.UUID) error {
	query, args, err := sq.Delete("family_places").
		Where(sq.Eq{"id": placeID, "family_id": familyID}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return err
	}
	res, err := r.dbGetter(ctx).ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if rows, rowsErr := res.RowsAffected(); rowsErr == nil && rows == 0 {
		return errx.NotFound
	}
	return nil
}

func (r *familyRepository) GetPingActorContext(ctx context.Context, familyID, userID uuid.UUID) (dto.PingActorContext, error) {
	var actorCtx dto.PingActorContext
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
		return dto.PingActorContext{}, errx.Forbidden
	}
	return actorCtx, err
}

func (r *familyRepository) CreatePing(ctx context.Context, id, familyID, senderID uuid.UUID, targetUserID *uuid.UUID, message *string) (dto.FamilyPing, error) {
	query, args, err := sq.Insert("family_pings").
		Columns("id", "family_id", "sender_id", "target_user_id", "message").
		Values(id, familyID, senderID, targetUserID, message).
		Suffix("RETURNING id, family_id, sender_id, target_user_id, message, created_at").
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return dto.FamilyPing{}, err
	}
	var ping dto.FamilyPing
	err = r.dbGetter(ctx).GetContext(ctx, &ping, query, args...)
	return ping, err
}

func (r *familyRepository) EnqueueNotificationOutbox(ctx context.Context, id uuid.UUID, eventType string, familyID, actorUserID uuid.UUID, payload []byte) error {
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

func (r *familyRepository) ListTimelineRecords(ctx context.Context, familyID uuid.UUID, limit int) ([]dto.TimelineRecord, error) {
	records := []dto.TimelineRecord{}
	err := r.dbGetter(ctx).SelectContext(ctx, &records, `SELECT id, type, actor_user_id, actor_name, message,
		place_name, place_category, target_user_id, target_name, subject_user_id, subject_name, lat, lng, created_at
		FROM (
			SELECT s.id, 'sos'::text AS type, s.user_id AS actor_user_id, u.display_name AS actor_name,
				NULL::text AS message, NULL::text AS place_name, NULL::text AS place_category,
				NULL::uuid AS target_user_id, NULL::text AS target_name,
				s.user_id AS subject_user_id, u.display_name AS subject_name,
				ST_Y(s.point) AS lat, ST_X(s.point) AS lng,
				s.created_at
			FROM sos_events s
			JOIN users u ON u.id = s.user_id
			WHERE s.family_id = $1

			UNION ALL

			SELECT s.id, 'sos_resolved'::text AS type, NULL::uuid AS actor_user_id, 'Koordinator Keluarga'::text AS actor_name,
				NULL::text AS message, NULL::text AS place_name, NULL::text AS place_category,
				NULL::uuid AS target_user_id, NULL::text AS target_name,
				s.user_id AS subject_user_id, u.display_name AS subject_name,
				ST_Y(s.point) AS lat, ST_X(s.point) AS lng,
				s.resolved_at AS created_at
			FROM sos_events s
			JOIN users u ON u.id = s.user_id
			WHERE s.family_id = $1 AND s.resolved_at IS NOT NULL

			UNION ALL

			SELECT c.id, 'checkin'::text AS type, c.user_id AS actor_user_id, u.display_name AS actor_name,
				c.message, NULL::text AS place_name, NULL::text AS place_category,
				NULL::uuid AS target_user_id, NULL::text AS target_name,
				NULL::uuid AS subject_user_id, NULL::text AS subject_name,
				ST_Y(c.point) AS lat, ST_X(c.point) AS lng,
				c.created_at
			FROM checkins c
			JOIN users u ON u.id = c.user_id
			WHERE c.family_id = $1

			UNION ALL

			SELECT p.id, 'ping'::text AS type, p.sender_id AS actor_user_id, u.display_name AS actor_name,
				p.message, NULL::text AS place_name, NULL::text AS place_category,
				p.target_user_id, tu.display_name AS target_name,
				NULL::uuid AS subject_user_id, NULL::text AS subject_name,
				NULL::double precision AS lat, NULL::double precision AS lng,
				p.created_at
			FROM family_pings p
			JOIN users u ON u.id = p.sender_id
			LEFT JOIN users tu ON tu.id = p.target_user_id
			WHERE p.family_id = $1

			UNION ALL

			SELECT fp.id, 'place_added'::text AS type, fp.created_by AS actor_user_id, u.display_name AS actor_name,
				NULL::text AS message, fp.name AS place_name, fp.category AS place_category,
				NULL::uuid AS target_user_id, NULL::text AS target_name,
				NULL::uuid AS subject_user_id, NULL::text AS subject_name,
				ST_Y(fp.point) AS lat, ST_X(fp.point) AS lng,
				fp.created_at
			FROM family_places fp
			JOIN users u ON u.id = fp.created_by
			WHERE fp.family_id = $1
		) timeline
		ORDER BY created_at DESC, id DESC
		LIMIT $2`, familyID, limit)
	return records, err
}
