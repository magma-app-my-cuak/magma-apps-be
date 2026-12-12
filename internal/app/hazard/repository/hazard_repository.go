package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
)

func (r *hazardRepository) ListHazardSnapshots(ctx context.Context, demo bool) ([]entity.HazardSnapshot, error) {
	builder := sq.Select("feed", "data_mode", "items::text AS items_json", "fetched_at").
		Options("DISTINCT ON (feed)").From("hazard_snapshots").OrderBy("feed", "data_mode")
	if !demo {
		builder = builder.Where(sq.Eq{"data_mode": "live"})
	}
	query, args, err := builder.PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return nil, err
	}
	snapshots := []entity.HazardSnapshot{}
	err = r.dbGetter(ctx).SelectContext(ctx, &snapshots, query, args...)
	return snapshots, err
}

func (r *hazardRepository) UpsertHazardSnapshot(ctx context.Context, feed string, items []dto.Hazard, raw json.RawMessage, fetchedAt time.Time) error {
	encoded, err := json.Marshal(items)
	if err != nil {
		return err
	}
	query, args, err := sq.Insert("hazard_snapshots").
		Columns("feed", "data_mode", "items", "raw", "fetched_at").
		Values(feed, "live", sq.Expr("?::jsonb", string(encoded)), sq.Expr("?::jsonb", string(raw)), fetchedAt).
		Suffix(`ON CONFLICT (feed, data_mode) DO UPDATE
   SET items = EXCLUDED.items, raw = EXCLUDED.raw, fetched_at = EXCLUDED.fetched_at
   WHERE EXCLUDED.fetched_at >= hazard_snapshots.fetched_at`).
		PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return err
	}
	_, err = r.dbGetter(ctx).ExecContext(ctx, query, args...)
	return err
}

func (r *hazardRepository) GetLiveHazardSnapshot(ctx context.Context, feed string) (entity.HazardSnapshot, bool, error) {
	var snapshot entity.HazardSnapshot
	err := r.dbGetter(ctx).GetContext(ctx, &snapshot, `SELECT feed, data_mode, items::text AS items_json, fetched_at
		FROM hazard_snapshots
		WHERE feed = $1 AND data_mode = 'live'
		FOR UPDATE`, feed)
	if errors.Is(err, sql.ErrNoRows) {
		return entity.HazardSnapshot{}, false, nil
	}
	if err != nil {
		return entity.HazardSnapshot{}, false, err
	}
	return snapshot, true, nil
}

func (r *hazardRepository) EnqueueHazardOutbox(ctx context.Context, id uuid.UUID, eventType string, payload []byte) error {
	query, args, err := sq.Insert("notification_outbox").
		Columns("id", "event_type", "family_id", "actor_user_id", "payload").
		Values(id, eventType, nil, nil, sq.Expr("?::jsonb", string(payload))).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return err
	}
	_, err = r.dbGetter(ctx).ExecContext(ctx, query, args...)
	return err
}
