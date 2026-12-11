package repository

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
)

func (r *familyRepository) ListFamilies(ctx context.Context, userID uuid.UUID) ([]dto.Family, error) {
	query, args, err := sq.Select("f.id", "f.name", "m.role").From("families f").
		Join("family_members m ON m.family_id = f.id").Where(sq.Eq{"m.user_id": userID}).
		OrderBy("f.name", "f.id").PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return nil, err
	}
	families := []dto.Family{}
	err = r.dbGetter(ctx).SelectContext(ctx, &families, query, args...)
	return families, err
}

func (r *familyRepository) GetFamilyMembers(ctx context.Context, userID, familyID uuid.UUID, contextID string) ([]dto.FamilyMember, error) {
	members := []dto.FamilyMember{}
	err := r.dbGetter(ctx).SelectContext(ctx, &members, `SELECT m.user_id, u.display_name, m.role,
		ST_Y(visible.point) AS lat, ST_X(visible.point) AS lng, visible.recorded_at,
		checkin.created_at AS check_in_at, sos.created_at IS NOT NULL AS sos_active
		FROM family_members requester
		JOIN family_members m ON m.family_id = requester.family_id
		JOIN users u ON u.id = m.user_id
		LEFT JOIN member_last_location loc ON loc.user_id = m.user_id AND (m.sharing_mode = 'always' OR m.user_id = $1)
		LEFT JOIN LATERAL (
			SELECT created_at, point FROM checkins WHERE family_id = m.family_id AND user_id = m.user_id
			AND context_id IS NOT DISTINCT FROM NULLIF($3, '') ORDER BY created_at DESC, id DESC LIMIT 1
		) checkin ON true
		LEFT JOIN LATERAL (
			SELECT created_at, point FROM sos_events WHERE family_id = m.family_id AND user_id = m.user_id AND resolved_at IS NULL
		) sos ON true
		LEFT JOIN LATERAL (
			SELECT point, recorded_at FROM (
				SELECT loc.point, loc.recorded_at
				UNION ALL SELECT sos.point, sos.created_at WHERE m.sharing_mode <> 'paused' OR m.user_id = $1
				UNION ALL SELECT checkin.point, checkin.created_at WHERE checkin.created_at > now() - interval '6 hours'
				AND (m.sharing_mode <> 'paused' OR m.user_id = $1)
			) positions WHERE point IS NOT NULL ORDER BY recorded_at DESC LIMIT 1
		) visible ON true
		WHERE requester.user_id = $1 AND requester.family_id = $2 ORDER BY u.display_name, m.user_id`, userID, familyID, contextID)
	return members, err
}
