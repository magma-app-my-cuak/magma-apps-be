package identity_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/identity/repository"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type fakeIdentityDB struct {
	getFn  func(context.Context, any, string, ...any) error
	execFn func(context.Context, string, ...any) (sql.Result, error)
}

func (f fakeIdentityDB) GetContext(ctx context.Context, dest any, query string, args ...any) error {
	if f.getFn != nil {
		return f.getFn(ctx, dest, query, args...)
	}
	return nil
}

func (f fakeIdentityDB) SelectContext(context.Context, any, string, ...any) error {
	return nil
}

func (f fakeIdentityDB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if f.execFn != nil {
		return f.execFn(ctx, query, args...)
	}
	return nil, nil
}

func TestIdentityRepositoryGetUserProfile(t *testing.T) {
	userID := uuid.New()
	var capturedQuery string
	var capturedArgs []any
	repo := repository.NewIdentityRepository(func(context.Context) database.DB {
		return fakeIdentityDB{
			getFn: func(_ context.Context, dest any, query string, args ...any) error {
				capturedQuery = query
				capturedArgs = args
				p := dest.(*dto.UserProfile)
				p.ID = userID
				p.DisplayName = "Dina"
				p.SharingMode = "always"
				return nil
			},
		}
	})

	profile, err := repo.GetUserProfile(t.Context(), userID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if profile.ID != userID || profile.DisplayName != "Dina" {
		t.Fatalf("unexpected profile: %+v", profile)
	}
	if !strings.Contains(capturedQuery, "FROM users") || !strings.Contains(capturedQuery, "emergency_contact") || !strings.Contains(capturedQuery, "WHERE id = $1") || len(capturedArgs) != 1 || capturedArgs[0] != userID.String() {
		t.Fatalf("unexpected query %q args=%v", capturedQuery, capturedArgs)
	}

	notFoundRepo := repository.NewIdentityRepository(func(context.Context) database.DB {
		return fakeIdentityDB{getFn: func(context.Context, any, string, ...any) error { return sql.ErrNoRows }}
	})
	if _, err := notFoundRepo.GetUserProfile(t.Context(), userID); !errors.Is(err, errx.NotFound) {
		t.Fatalf("expected errx.NotFound, got %v", err)
	}
}

func TestIdentityRepositoryUpdateUserProfileAndSyncSharingMode(t *testing.T) {
	userID := uuid.New()

	t.Run("partial display_name and clear emergency_contact", func(t *testing.T) {
		var queries []string
		var argsList [][]any
		repo := repository.NewIdentityRepository(func(context.Context) database.DB {
			return fakeIdentityDB{
				getFn: func(_ context.Context, dest any, query string, args ...any) error {
					queries = append(queries, query)
					argsList = append(argsList, args)
					p := dest.(*dto.UserProfile)
					p.ID = userID
					p.DisplayName = "Dina"
					p.SharingMode = "always"
					return nil
				},
			}
		})

		name := "Dina"
		if _, err := repo.UpdateUserProfile(t.Context(), userID, dto.ProfileUpdate{DisplayName: &name}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(queries[0], "SET display_name = $1") || strings.Contains(queries[0], "emergency_contact =") || !strings.Contains(queries[0], "WHERE id = $2") || !strings.Contains(queries[0], "RETURNING id, display_name, phone_e164, emergency_contact, sharing_mode") {
			t.Fatalf("unexpected partial update SQL: %s", queries[0])
		}
		if len(argsList[0]) != 2 || argsList[0][0] != "Dina" || argsList[0][1] != userID.String() {
			t.Fatalf("unexpected partial update args: %v", argsList[0])
		}

		if _, err := repo.UpdateUserProfile(t.Context(), userID, dto.ProfileUpdate{SetEmergencyContact: true, EmergencyContact: nil}); err != nil {
			t.Fatalf("unexpected error clearing emergency_contact: %v", err)
		}
		if !strings.Contains(queries[1], "SET emergency_contact = NULL") || !strings.Contains(queries[1], "WHERE id = $1") {
			t.Fatalf("expected NULL assignment in SQL, got %s", queries[1])
		}
		if len(argsList[1]) != 1 || argsList[1][0] != userID.String() {
			t.Fatalf("unexpected clear emergency_contact args: %v", argsList[1])
		}

		contact := "Ibu (+62811)"
		mode := "paused"
		if _, err := repo.UpdateUserProfile(t.Context(), userID, dto.ProfileUpdate{
			DisplayName:         &name,
			SetEmergencyContact: true,
			EmergencyContact:    &contact,
			SharingMode:         &mode,
		}); err != nil {
			t.Fatalf("unexpected error on full update: %v", err)
		}
		if !strings.Contains(queries[2], "SET display_name = $1, emergency_contact = $2, sharing_mode = $3") || !strings.Contains(queries[2], "WHERE id = $4") {
			t.Fatalf("unexpected full update SQL: %s", queries[2])
		}
		if len(argsList[2]) != 4 || argsList[2][0] != name || argsList[2][1] != contact || argsList[2][2] != mode || argsList[2][3] != userID.String() {
			t.Fatalf("unexpected full update args: %v", argsList[2])
		}
	})

	t.Run("empty update returns invalid and no rows returns not found", func(t *testing.T) {
		repo := repository.NewIdentityRepository(func(context.Context) database.DB {
			return fakeIdentityDB{getFn: func(context.Context, any, string, ...any) error { return sql.ErrNoRows }}
		})
		if _, err := repo.UpdateUserProfile(t.Context(), userID, dto.ProfileUpdate{}); err == nil {
			t.Fatal("expected error for empty ProfileUpdate")
		}
		mode := "paused"
		if _, err := repo.UpdateUserProfile(t.Context(), userID, dto.ProfileUpdate{SharingMode: &mode}); !errors.Is(err, errx.NotFound) {
			t.Fatalf("expected errx.NotFound, got %v", err)
		}
	})

	t.Run("sync sharing mode targets family_members", func(t *testing.T) {
		var capturedQuery string
		var capturedArgs []any
		repo := repository.NewIdentityRepository(func(context.Context) database.DB {
			return fakeIdentityDB{
				execFn: func(_ context.Context, query string, args ...any) (sql.Result, error) {
					capturedQuery = query
					capturedArgs = args
					return nil, nil
				},
			}
		})
		if err := repo.SyncUserSharingMode(t.Context(), userID, "emergency_only"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(capturedQuery, "UPDATE family_members SET sharing_mode = $1 WHERE user_id = $2") ||
			len(capturedArgs) != 2 || capturedArgs[0] != "emergency_only" || capturedArgs[1] != userID.String() {
			t.Fatalf("unexpected sync query %q args=%v", capturedQuery, capturedArgs)
		}
	})
}

func TestIdentityRepositoryUpsertDeviceToken(t *testing.T) {
	deviceID, userID := uuid.New(), uuid.New()
	loc := time.FixedZone("WIB", 7*3600)
	nonUTC := time.Date(2026, 12, 12, 15, 30, 0, 0, loc)
	var capturedQuery string
	var capturedArgs []any
	repo := repository.NewIdentityRepository(func(context.Context) database.DB {
		return fakeIdentityDB{
			getFn: func(_ context.Context, dest any, query string, args ...any) error {
				capturedQuery = query
				capturedArgs = args
				reg := dest.(*dto.DeviceRegistration)
				reg.ID = deviceID
				reg.Platform = "ios"
				reg.UpdatedAt = nonUTC
				return nil
			},
		}
	})

	got, err := repo.UpsertDeviceToken(t.Context(), deviceID, userID, "fcm-tok", "ios")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(capturedQuery, "ON CONFLICT (fcm_token) DO UPDATE") || !strings.Contains(capturedQuery, "SET user_id = EXCLUDED.user_id") {
		t.Fatalf("unexpected upsert query: %s", capturedQuery)
	}
	if len(capturedArgs) != 4 || capturedArgs[0] != deviceID || capturedArgs[1] != userID || capturedArgs[2] != "fcm-tok" || capturedArgs[3] != "ios" {
		t.Fatalf("unexpected upsert args: %v", capturedArgs)
	}
	if got.ID != deviceID || got.Platform != "ios" || got.UpdatedAt.Location() != time.UTC || !got.UpdatedAt.Equal(nonUTC) {
		t.Fatalf("unexpected registration: %+v", got)
	}

	fkRepo := repository.NewIdentityRepository(func(context.Context) database.DB {
		return fakeIdentityDB{
			getFn: func(context.Context, any, string, ...any) error {
				return &pgconn.PgError{Code: "23503"}
			},
		}
	})
	if _, err := fkRepo.UpsertDeviceToken(t.Context(), deviceID, userID, "fcm-tok", "ios"); !errors.Is(err, errx.Unauthorized) {
		t.Fatalf("expected errx.Unauthorized on FK violation 23503, got %v", err)
	}
}
