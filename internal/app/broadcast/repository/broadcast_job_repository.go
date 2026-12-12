package repository

import (
	"context"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/entity"
)

func (r *broadcastRepository) InsertOutboxEvent(ctx context.Context, eventID, batchID uuid.UUID) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `INSERT INTO outbox_events (id,batch_id) VALUES ($1,$2)`, eventID, batchID)
	return err
}

func (r *broadcastRepository) ClaimOutboxEvents(ctx context.Context) ([]entity.BroadcastOutboxEvent, error) {
	events := []entity.BroadcastOutboxEvent{}
	err := r.dbGetter(ctx).SelectContext(ctx, &events, `WITH due AS (
   SELECT e.id FROM outbox_events e JOIN broadcast_batches b ON b.id = e.batch_id
   WHERE b.status = 'queued' AND e.lease_until <= now()
   AND (e.published_at IS NULL OR e.published_at < now() - interval '3 minutes')
   ORDER BY e.lease_until,e.id LIMIT 20 FOR UPDATE OF e SKIP LOCKED
  )
  UPDATE outbox_events e SET lease_until = now() + interval '30 seconds'
  FROM due WHERE e.id = due.id RETURNING e.id,e.batch_id`)
	return events, err
}

func (r *broadcastRepository) MarkOutboxPublished(ctx context.Context, eventID uuid.UUID) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `UPDATE outbox_events SET published_at = now() WHERE id = $1`, eventID)
	return err
}

func (r *broadcastRepository) SetRecipientStatus(ctx context.Context, batchID uuid.UUID, phoneHash, status string) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `UPDATE broadcast_recipients SET status = $3
 WHERE batch_id = $1 AND phone_hash = $2 AND status = 'queued'`, batchID, phoneHash, status)
	return err
}

func (r *broadcastRepository) FinishBatch(ctx context.Context, batchID uuid.UUID, status string) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `UPDATE broadcast_batches SET status = $2,finished_at = now()
 WHERE id = $1 AND status = 'queued'`, batchID, status)
	return err
}
