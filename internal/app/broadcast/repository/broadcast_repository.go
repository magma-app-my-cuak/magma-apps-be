package repository

import (
	"context"
	"database/sql"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

const batchFields = "b.id, b.preview_id, b.operator_id, b.status, b.created_at, b.finished_at"

func (r *broadcastRepository) LockOperator(ctx context.Context, operatorID uuid.UUID) error {
	var id uuid.UUID
	err := r.dbGetter(ctx).GetContext(ctx, &id, `SELECT id FROM operator_accounts WHERE id = $1 AND enabled FOR UPDATE`, operatorID)
	if errors.Is(err, sql.ErrNoRows) {
		return errx.Unauthorized
	}
	return err
}

func (r *broadcastRepository) OperatorEnabled(ctx context.Context, operatorID uuid.UUID) (bool, error) {
	var enabled bool
	err := r.dbGetter(ctx).GetContext(ctx, &enabled, `SELECT EXISTS (SELECT 1 FROM operator_accounts WHERE id = $1 AND enabled)`, operatorID)
	return enabled, err
}

func (r *broadcastRepository) InsertPreview(ctx context.Context, preview entity.BroadcastPreview) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `INSERT INTO broadcast_previews
  (id, operator_id, scope_filter, message, category, selection_hash, expires_at)
  VALUES ($1,$2,$3::jsonb,$4,$5,$6,$7)`, preview.ID, preview.OperatorID, preview.FilterJSON,
		preview.Message, preview.Category, preview.SelectionHash, preview.ExpiresAt)
	return err
}

func (r *broadcastRepository) GetPreview(ctx context.Context, operatorID, previewID uuid.UUID, lock bool) (entity.BroadcastPreview, error) {
	query := `SELECT scope_filter::text AS scope_filter, message, category, selection_hash, expires_at
  FROM broadcast_previews WHERE id = $1 AND operator_id = $2`
	if lock {
		query += " FOR UPDATE"
	}
	preview := entity.BroadcastPreview{ID: previewID, OperatorID: operatorID}
	err := r.dbGetter(ctx).GetContext(ctx, &preview, query, previewID, operatorID)
	if errors.Is(err, sql.ErrNoRows) {
		err = errx.NotFound
	}
	return preview, err
}

func (r *broadcastRepository) GetBatchByKey(ctx context.Context, operatorID uuid.UUID, key string) (*entity.BroadcastBatch, error) {
	return r.findBatch(ctx, `SELECT `+batchFields+` FROM broadcast_idempotency i
  JOIN broadcast_batches b ON b.id = i.batch_id WHERE i.operator_id = $1 AND i.idempotency_key = $2 FOR SHARE OF b`, operatorID, key)
}

func (r *broadcastRepository) GetBatchByPreview(ctx context.Context, operatorID, previewID uuid.UUID) (*entity.BroadcastBatch, error) {
	return r.findBatch(ctx, `SELECT `+batchFields+` FROM broadcast_batches b WHERE b.operator_id = $1 AND b.preview_id = $2 FOR SHARE OF b`, operatorID, previewID)
}

func (r *broadcastRepository) findBatch(ctx context.Context, query string, args ...any) (*entity.BroadcastBatch, error) {
	var batch entity.BroadcastBatch
	err := r.dbGetter(ctx).GetContext(ctx, &batch, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &batch, err
}

func (r *broadcastRepository) GetBatch(ctx context.Context, operatorID, batchID uuid.UUID) (entity.BroadcastBatch, error) {
	var batch entity.BroadcastBatch
	err := r.dbGetter(ctx).GetContext(ctx, &batch, `SELECT `+batchFields+` FROM broadcast_batches b WHERE b.id = $1 AND b.operator_id = $2 FOR SHARE OF b`, batchID, operatorID)
	if errors.Is(err, sql.ErrNoRows) {
		err = errx.NotFound
	}
	return batch, err
}

func (r *broadcastRepository) LockBatch(ctx context.Context, batchID uuid.UUID) (entity.BroadcastBatch, error) {
	var batch entity.BroadcastBatch
	err := r.dbGetter(ctx).GetContext(ctx, &batch, `SELECT `+batchFields+` FROM broadcast_batches b WHERE b.id = $1 FOR UPDATE`, batchID)
	if errors.Is(err, sql.ErrNoRows) {
		err = errx.NotFound
	}
	return batch, err
}

func (r *broadcastRepository) InsertBatch(ctx context.Context, batch entity.BroadcastBatch) (entity.BroadcastBatch, error) {
	err := r.dbGetter(ctx).GetContext(ctx, &batch, `INSERT INTO broadcast_batches (id,preview_id,operator_id,status)
  VALUES ($1,$2,$3,'queued') RETURNING id,preview_id,operator_id,status,created_at,finished_at`, batch.ID, batch.PreviewID, batch.OperatorID)
	return batch, err
}

func (r *broadcastRepository) InsertIdempotencyKey(ctx context.Context, operatorID uuid.UUID, key string, batchID uuid.UUID) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `INSERT INTO broadcast_idempotency (operator_id,idempotency_key,batch_id) VALUES ($1,$2,$3)`, operatorID, key, batchID)
	return err
}

func (r *broadcastRepository) InsertRecipients(ctx context.Context, batchID uuid.UUID, recipients []entity.BroadcastRecipient) error {
	if len(recipients) == 0 {
		return nil
	}
	builder := sq.Insert("broadcast_recipients").Columns("batch_id", "phone_hash", "masked_phone", "approved_users")
	for _, recipient := range recipients {
		builder = builder.Values(batchID, recipient.PhoneHash, recipient.MaskedPhone, sq.Expr("?::jsonb", recipient.ApprovedUsersJSON))
	}
	query, args, err := builder.PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return err
	}
	_, err = r.dbGetter(ctx).ExecContext(ctx, query, args...)
	return err
}

func (r *broadcastRepository) ListRecipients(ctx context.Context, batchID uuid.UUID) ([]entity.BroadcastRecipient, error) {
	recipients := []entity.BroadcastRecipient{}
	err := r.dbGetter(ctx).SelectContext(ctx, &recipients, `SELECT phone_hash,masked_phone,approved_users::text AS approved_users,status
 FROM broadcast_recipients WHERE batch_id = $1 ORDER BY phone_hash`, batchID)
	return recipients, err
}

func (r *broadcastRepository) RecordAudit(ctx context.Context, operatorID uuid.UUID, action string, resourceID uuid.UUID, filterJSON string) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `INSERT INTO audit_events (operator_id,action,resource_id,scope_filter) VALUES ($1,$2,$3,$4::jsonb)`, operatorID, action, resourceID, filterJSON)
	return err
}
