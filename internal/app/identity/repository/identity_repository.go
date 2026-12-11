package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (r *identityRepository) ResolveFirebaseUser(ctx context.Context, newID uuid.UUID, uid string) (uuid.UUID, error) {
	var userID uuid.UUID
	err := r.dbGetter(ctx).GetContext(ctx, &userID, `INSERT INTO users (id, firebase_uid, display_name)
		VALUES ($1, $2, 'Pengguna CUAK') ON CONFLICT (firebase_uid) DO UPDATE
		SET firebase_uid = EXCLUDED.firebase_uid RETURNING id`, newID, uid)
	return userID, err
}

func (r *identityRepository) UserExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.dbGetter(ctx).GetContext(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, id)
	return exists, err
}

func (r *identityRepository) OperatorCredentials(ctx context.Context, username string) (uuid.UUID, string, error) {
	query, args, err := sq.Select("id", "password_hash").From("operator_accounts").
		Where(sq.Eq{"username": username, "enabled": true}).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return uuid.Nil, "", err
	}
	var record struct {
		ID   uuid.UUID `db:"id"`
		Hash string    `db:"password_hash"`
	}
	err = r.dbGetter(ctx).GetContext(ctx, &record, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, "", errx.Unauthorized
	}
	return record.ID, record.Hash, err
}

func (r *identityRepository) CreateOperatorSession(ctx context.Context, operatorID uuid.UUID, tokenHash []byte, expiresAt time.Time, passwordHash string) error {
	var id uuid.UUID
	err := r.dbGetter(ctx).GetContext(ctx, &id, `WITH account AS (
		SELECT id FROM operator_accounts WHERE id = $1 AND enabled AND password_hash = $4 FOR SHARE
	) INSERT INTO operator_sessions (operator_id, token_hash, expires_at)
	SELECT id, $2, $3 FROM account RETURNING operator_id`, operatorID, tokenHash, expiresAt, passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return errx.Unauthorized
	}
	return err
}

func (r *identityRepository) GetOperatorSession(ctx context.Context, tokenHash []byte) (dto.Operator, error) {
	var operator dto.Operator
	err := r.dbGetter(ctx).GetContext(ctx, &operator, `SELECT a.id, a.username FROM operator_sessions s
		JOIN operator_accounts a ON a.id = s.operator_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now() AND a.enabled`, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return operator, errx.Unauthorized
	}
	if err != nil {
		return operator, err
	}
	operator.RegionIDs = []string{}
	err = r.dbGetter(ctx).SelectContext(ctx, &operator.RegionIDs, `SELECT region_id FROM operator_region_scopes WHERE operator_id = $1 ORDER BY region_id`, operator.ID)
	return operator, err
}

func (r *identityRepository) ListOperatorRegions(ctx context.Context, operatorID uuid.UUID, regionID string, demoMode bool) ([]dto.OperatorRegion, error) {
	regions := []dto.OperatorRegion{}
	err := r.dbGetter(ctx).SelectContext(ctx, &regions, `SELECT r.id, r.parent_id, r.name, r.level, r.source,
		r.boundary_version, r.data_mode, ST_AsGeoJSON(r.boundary) AS boundary_json FROM regions r
		WHERE ($2 = '' OR r.id = $2) AND (r.data_mode = 'live' OR $3)
		AND EXISTS (SELECT 1 FROM operator_region_scopes s WHERE s.operator_id = $1 AND (s.region_id = r.id OR s.region_id = r.parent_id))
		ORDER BY r.parent_id NULLS FIRST, r.name, r.id`, operatorID, regionID, demoMode)
	return regions, err
}

func (r *identityRepository) RevokeOperatorSession(ctx context.Context, tokenHash []byte) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `UPDATE operator_sessions SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	return err
}

func (r *identityRepository) UpsertOperator(ctx context.Context, newID uuid.UUID, username, passwordHash string) (uuid.UUID, error) {
	var operatorID uuid.UUID
	err := r.dbGetter(ctx).GetContext(ctx, &operatorID, `INSERT INTO operator_accounts (id, username, password_hash)
		VALUES ($1,$2,$3) ON CONFLICT (username) DO UPDATE SET password_hash = EXCLUDED.password_hash RETURNING id`, newID, username, passwordHash)
	return operatorID, err
}

func (r *identityRepository) AssignOperatorRegion(ctx context.Context, operatorID uuid.UUID, regionID string) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `INSERT INTO operator_region_scopes (operator_id, region_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, operatorID, regionID)
	return err
}

func (r *identityRepository) RevokeOperatorSessions(ctx context.Context, operatorID uuid.UUID) error {
	_, err := r.dbGetter(ctx).ExecContext(ctx, `UPDATE operator_sessions SET revoked_at = now() WHERE operator_id = $1 AND revoked_at IS NULL`, operatorID)
	return err
}
