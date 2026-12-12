package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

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

func (r *identityRepository) GetUserProfile(ctx context.Context, userID uuid.UUID) (dto.UserProfile, error) {
	query, args, err := sq.Select("id", "display_name", "phone_e164", "emergency_contact", "sharing_mode").
		From("users").
		Where(sq.Eq{"id": userID}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return dto.UserProfile{}, err
	}
	var profile dto.UserProfile
	err = r.dbGetter(ctx).GetContext(ctx, &profile, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return dto.UserProfile{}, errx.NotFound
	}
	return profile, err
}

func (r *identityRepository) UpdateUserProfile(ctx context.Context, userID uuid.UUID, input dto.ProfileUpdate) (dto.UserProfile, error) {
	builder := sq.Update("users").Where(sq.Eq{"id": userID}).PlaceholderFormat(sq.Dollar)
	hasUpdates := false
	if input.DisplayName != nil {
		builder = builder.Set("display_name", *input.DisplayName)
		hasUpdates = true
	}
	if input.SetEmergencyContact {
		if input.EmergencyContact == nil {
			builder = builder.Set("emergency_contact", sq.Expr("NULL"))
		} else {
			builder = builder.Set("emergency_contact", *input.EmergencyContact)
		}
		hasUpdates = true
	}
	if input.SharingMode != nil {
		builder = builder.Set("sharing_mode", *input.SharingMode)
		hasUpdates = true
	}
	if !hasUpdates {
		return dto.UserProfile{}, errx.Invalid("at least one profile field must be provided")
	}
	query, args, err := builder.Suffix("RETURNING id, display_name, phone_e164, emergency_contact, sharing_mode").ToSql()
	if err != nil {
		return dto.UserProfile{}, err
	}
	var profile dto.UserProfile
	err = r.dbGetter(ctx).GetContext(ctx, &profile, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return dto.UserProfile{}, errx.NotFound
	}
	return profile, err
}

func (r *identityRepository) SyncUserSharingMode(ctx context.Context, userID uuid.UUID, sharingMode string) error {
	query, args, err := sq.Update("family_members").
		Set("sharing_mode", sharingMode).
		Where(sq.Eq{"user_id": userID}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return err
	}
	_, err = r.dbGetter(ctx).ExecContext(ctx, query, args...)
	return err
}

func (r *identityRepository) UpsertDeviceToken(ctx context.Context, deviceID, userID uuid.UUID, token, platform string) (dto.DeviceRegistration, error) {
	var reg dto.DeviceRegistration
	err := r.dbGetter(ctx).GetContext(ctx, &reg, `INSERT INTO user_devices (id, user_id, fcm_token, platform, updated_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (fcm_token) DO UPDATE
		SET user_id = EXCLUDED.user_id, platform = EXCLUDED.platform, updated_at = now()
		RETURNING id, platform, updated_at`, deviceID, userID, token, platform)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.SQLState() == "23503" {
		return dto.DeviceRegistration{}, errx.Unauthorized
	}
	if err != nil {
		return dto.DeviceRegistration{}, err
	}
	reg.UpdatedAt = reg.UpdatedAt.UTC()
	return reg, nil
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
