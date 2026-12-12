package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (r *familyRepository) ListFamilies(ctx context.Context, userID uuid.UUID) ([]dto.Family, error) {
	query, args, err := sq.Select(
		"f.id",
		"f.name",
		"m.role",
		"f.invite_code",
		"f.invite_expires_at",
		"(SELECT COUNT(*) FROM family_members fm WHERE fm.family_id = f.id) AS member_count",
	).
		From("families f").
		Join("family_members m ON m.family_id = f.id").
		Where(sq.Eq{"m.user_id": userID}).
		OrderBy("f.name", "f.id").
		PlaceholderFormat(sq.Dollar).
		ToSql()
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

func (r *familyRepository) CreateFamily(ctx context.Context, id uuid.UUID, name, inviteCode string, inviteExpiresAt time.Time, createdBy uuid.UUID) (dto.FamilyCreated, error) {
	query, args, err := sq.Insert("families").
		Columns("id", "name", "invite_code", "invite_expires_at", "created_by").
		Values(id, name, inviteCode, inviteExpiresAt, createdBy).
		Suffix("RETURNING id, name, invite_code, invite_expires_at").
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return dto.FamilyCreated{}, err
	}
	var created dto.FamilyCreated
	err = r.withOptionalSavepoint(ctx, "sp_family_create", func() error {
		return r.dbGetter(ctx).GetContext(ctx, &created, query, args...)
	})
	if err != nil {
		return dto.FamilyCreated{}, err
	}
	created.Role = "coordinator"
	return created, nil
}

func (r *familyRepository) InsertFamilyMemberFromUser(ctx context.Context, familyID, userID uuid.UUID, role string) error {
	var sharingMode string
	err := r.dbGetter(ctx).GetContext(ctx, &sharingMode, `SELECT sharing_mode FROM users WHERE id = $1`, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return errx.Unauthorized
	}
	if err != nil {
		return err
	}
	query, args, err := sq.Insert("family_members").
		Columns("family_id", "user_id", "role", "sharing_mode").
		Values(familyID, userID, role, sharingMode).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return err
	}
	_, err = r.dbGetter(ctx).ExecContext(ctx, query, args...)
	if isUniqueViolation(err) {
		return fiber.ErrConflict
	}
	return err
}

func (r *familyRepository) GetFamilyByInviteCode(ctx context.Context, inviteCode string) (dto.FamilyLookup, error) {
	var family dto.FamilyLookup
	err := r.dbGetter(ctx).GetContext(ctx, &family,
		`SELECT id, name, invite_code, invite_expires_at FROM families WHERE invite_code = $1 FOR SHARE`,
		inviteCode,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return dto.FamilyLookup{}, errx.NotFound
	}
	return family, err
}

func (r *familyRepository) FamilyExists(ctx context.Context, familyID uuid.UUID) (bool, error) {
	var exists bool
	err := r.dbGetter(ctx).GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM families WHERE id = $1)`, familyID)
	return exists, err
}

func (r *familyRepository) IsFamilyMember(ctx context.Context, familyID, userID uuid.UUID) (bool, error) {
	var exists bool
	err := r.dbGetter(ctx).GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM family_members WHERE family_id = $1 AND user_id = $2)`, familyID, userID)
	return exists, err
}

func (r *familyRepository) GetFamilyMemberRole(ctx context.Context, familyID, userID uuid.UUID) (string, error) {
	query, args, err := sq.Select("role").
		From("family_members").
		Where(sq.Eq{"family_id": familyID, "user_id": userID}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return "", err
	}
	var role string
	err = r.dbGetter(ctx).GetContext(ctx, &role, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errx.Forbidden
	}
	return role, err
}

func (r *familyRepository) GetFamilyDetail(ctx context.Context, familyID uuid.UUID) (dto.FamilyDetail, error) {
	query, args, err := sq.Select("id", "name", "invite_code", "invite_expires_at").
		From("families").
		Where(sq.Eq{"id": familyID}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return dto.FamilyDetail{}, err
	}
	var detail dto.FamilyDetail
	err = r.dbGetter(ctx).GetContext(ctx, &detail, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return dto.FamilyDetail{}, errx.NotFound
	}
	return detail, err
}

func (r *familyRepository) ListFamilyMembersSummary(ctx context.Context, familyID uuid.UUID) ([]dto.FamilyMemberSummary, error) {
	query, args, err := sq.Select("m.user_id", "u.display_name", "m.role", "m.sharing_mode", "m.joined_at").
		From("family_members m").
		Join("users u ON u.id = m.user_id").
		Where(sq.Eq{"m.family_id": familyID}).
		OrderBy("m.joined_at ASC", "u.display_name ASC", "m.user_id ASC").
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return nil, err
	}
	members := []dto.FamilyMemberSummary{}
	err = r.dbGetter(ctx).SelectContext(ctx, &members, query, args...)
	return members, err
}

func (r *familyRepository) LockFamilyMembers(ctx context.Context, familyID uuid.UUID) ([]dto.FamilyMemberLockRow, error) {
	rows := []dto.FamilyMemberLockRow{}
	err := r.dbGetter(ctx).SelectContext(ctx, &rows,
		`SELECT user_id, role FROM family_members WHERE family_id = $1 ORDER BY user_id FOR UPDATE`,
		familyID,
	)
	return rows, err
}

func (r *familyRepository) RotateInviteCode(ctx context.Context, familyID uuid.UUID, inviteCode string, inviteExpiresAt time.Time) (dto.InviteCode, error) {
	query, args, err := sq.Update("families").
		Set("invite_code", inviteCode).
		Set("invite_expires_at", inviteExpiresAt).
		Where(sq.Eq{"id": familyID}).
		Suffix("RETURNING invite_code, invite_expires_at").
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return dto.InviteCode{}, err
	}
	var rotated dto.InviteCode
	err = r.withOptionalSavepoint(ctx, "sp_family_rotate_invite", func() error {
		return r.dbGetter(ctx).GetContext(ctx, &rotated, query, args...)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return dto.InviteCode{}, errx.NotFound
	}
	return rotated, err
}

func (r *familyRepository) UpdateMemberRole(ctx context.Context, familyID, userID uuid.UUID, role string) (dto.FamilyMemberRole, error) {
	query, args, err := sq.Update("family_members").
		Set("role", role).
		Where(sq.Eq{"family_id": familyID, "user_id": userID}).
		Suffix("RETURNING family_id, user_id, role").
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return dto.FamilyMemberRole{}, err
	}
	var updated dto.FamilyMemberRole
	err = r.dbGetter(ctx).GetContext(ctx, &updated, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return dto.FamilyMemberRole{}, errx.NotFound
	}
	return updated, err
}

func (r *familyRepository) DeleteFamilyMember(ctx context.Context, familyID, userID uuid.UUID) error {
	query, args, err := sq.Delete("family_members").
		Where(sq.Eq{"family_id": familyID, "user_id": userID}).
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

// withOptionalSavepoint isolates SQL errors (such as 23505 invite-code collisions)
// inside an active PostgreSQL transaction without failing in autocommit mode.
func (r *familyRepository) withOptionalSavepoint(ctx context.Context, name string, fn func() error) error {
	db := r.dbGetter(ctx)
	_, spErr := db.ExecContext(ctx, "SAVEPOINT "+name)
	err := fn()
	if spErr == nil {
		if err != nil {
			_, _ = db.ExecContext(ctx, "ROLLBACK TO SAVEPOINT "+name)
			_, _ = db.ExecContext(ctx, "RELEASE SAVEPOINT "+name)
			return err
		}
		if _, relErr := db.ExecContext(ctx, "RELEASE SAVEPOINT "+name); relErr != nil {
			return relErr
		}
	}
	return err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
