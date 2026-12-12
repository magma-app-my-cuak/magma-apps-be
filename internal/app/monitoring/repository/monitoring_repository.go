package repository

import (
	"context"
	"encoding/json"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
)

// A district grant permits its parent as a filter, but never grants sibling districts.
func (r *monitoringRepository) ListScopedRegions(ctx context.Context, operatorID uuid.UUID) ([]dto.OperatorRegion, error) {
	regions := []dto.OperatorRegion{}
	err := r.dbGetter(ctx).SelectContext(ctx, &regions, `SELECT r.id, r.parent_id, r.name, r.level, r.source,
  r.boundary_version, r.data_mode, ST_AsGeoJSON(r.boundary) AS boundary_json
  FROM regions r WHERE ($2 OR r.data_mode = 'live') AND EXISTS (
   SELECT 1 FROM operator_region_scopes s JOIN regions g ON g.id = s.region_id
   WHERE s.operator_id = $1 AND ($2 OR g.data_mode = 'live')
   AND (g.id = r.id OR g.id = r.parent_id OR g.parent_id = r.id)
  ) ORDER BY r.id`, operatorID, r.demo)
	return regions, err
}

func (r *monitoringRepository) ListVisibleMembers(ctx context.Context, operatorID uuid.UUID, filter dto.MonitoringFilter, asOf time.Time) ([]entity.MonitoringRow, error) {
	rows := []entity.MonitoringRow{}
	err := r.dbGetter(ctx).SelectContext(ctx, &rows, `WITH selected AS (
  SELECT l.user_id, l.point, l.recorded_at, c.allow_sms, district.id AS district_id
  FROM member_last_location l
  JOIN user_consents c ON c.user_id = l.user_id AND c.allow_monitoring
  JOIN LATERAL (
   SELECT d.id, d.parent_id FROM regions d WHERE d.level = 'district'
    AND ($2 OR d.data_mode = 'live') AND ST_Covers(d.boundary, l.point)
   ORDER BY d.id LIMIT 1
  ) district ON true
  WHERE EXISTS (
   SELECT 1 FROM operator_region_scopes s JOIN regions g ON g.id = s.region_id
   WHERE s.operator_id = $1 AND ($2 OR g.data_mode = 'live')
   AND g.id IN (district.id, district.parent_id) AND ST_Covers(g.boundary, l.point)
  )
  AND ($3 = '' OR district.parent_id = $3)
  AND ($4 = '' OR district.id = $4)
  AND ($7::double precision IS NULL OR ST_DWithin(l.point::geography,
   ST_SetSRID(ST_MakePoint($6::double precision, $5::double precision), 4326)::geography, $7))
 ), visible AS (
  SELECT u.id AS user_id, u.display_name, s.district_id, ST_Y(s.point) AS lat, ST_X(s.point) AS lng,
   s.recorded_at, s.allow_sms, u.phone_e164, m.family_id, family.name AS family_name,
   CASE WHEN emergency.active THEN 'sos' WHEN EXISTS (
    SELECT 1 FROM checkins ci WHERE ci.family_id = m.family_id AND ci.user_id = m.user_id
    AND ci.context_id IS NOT DISTINCT FROM NULLIF($9, '') AND ci.created_at <= $8::timestamptz
    AND ci.created_at > $8::timestamptz - interval '6 hours'
   ) THEN 'safe' ELSE 'unconfirmed' END AS safety_status
  FROM selected s JOIN users u ON u.id = s.user_id
  JOIN family_members m ON m.user_id = u.id JOIN families family ON family.id = m.family_id
  CROSS JOIN LATERAL (SELECT EXISTS (
   SELECT 1 FROM sos_events e WHERE e.family_id = m.family_id AND e.user_id = m.user_id
   AND e.resolved_at IS NULL AND e.created_at <= $8::timestamptz
  ) AS active) emergency
  WHERE m.sharing_mode = 'always' OR (m.sharing_mode = 'emergency_only' AND emergency.active)
 )
 SELECT v.user_id, v.display_name, v.district_id, v.lat, v.lng, v.recorded_at,
  v.family_id, v.family_name, v.safety_status, v.allow_sms, v.phone_e164, count(*) OVER (PARTITION BY v.family_id) = (
  SELECT count(*) FROM family_members m WHERE m.family_id = v.family_id
 ) AS complete FROM visible v ORDER BY v.family_id, v.user_id`,
		operatorID, r.demo, filter.CityID, filter.DistrictID, filter.CenterLat, filter.CenterLng, filter.RadiusM, asOf, filter.ContextID)
	return rows, err
}

func (r *monitoringRepository) RecordDetailAccess(ctx context.Context, operatorID, familyID uuid.UUID, filter dto.MonitoringFilter, visible bool) error {
	data, err := json.Marshal(filter)
	if err != nil {
		return err
	}

	query, args, err := sq.Insert("monitoring_detail_audit").
		Columns("operator_id", "family_id", "scope_filter", "allowed").
		Values(operatorID, familyID, sq.Expr("?::jsonb", string(data)), visible).
		PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return err
	}
	_, err = r.dbGetter(ctx).ExecContext(ctx, query, args...)
	return err
}
