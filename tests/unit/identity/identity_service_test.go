package identity_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/identity/service"
)

type txMarkerKey struct{}

type spyTransactor struct {
	calls int
}

func (t *spyTransactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	t.calls++
	return fn(context.WithValue(ctx, txMarkerKey{}, true))
}

type identityRepoStub struct {
	contracts.IdentityRepository
	userExists         bool
	profile            dto.UserProfile
	getErr             error
	updateErr          error
	syncErr            error
	upsertErr          error
	upsertReg          dto.DeviceRegistration
	getProfileCalls    int
	updateProfileCalls int
	syncSharingCalls   int
	upsertDeviceCalls  int
	lastUpdateInput    dto.ProfileUpdate
	lastSyncMode       string
	lastUpsertDeviceID uuid.UUID
	lastUpsertUserID   uuid.UUID
	lastUpsertToken    string
	lastUpsertPlatform string
	updateSawTx        bool
	syncSawTx          bool
}

var _ contracts.IdentityRepository = (*identityRepoStub)(nil)

func (r *identityRepoStub) UserExists(context.Context, uuid.UUID) (bool, error) {
	return r.userExists, nil
}

func (r *identityRepoStub) GetUserProfile(context.Context, uuid.UUID) (dto.UserProfile, error) {
	r.getProfileCalls++
	if r.getErr != nil {
		return dto.UserProfile{}, r.getErr
	}
	return r.profile, nil
}

func (r *identityRepoStub) UpdateUserProfile(ctx context.Context, _ uuid.UUID, input dto.ProfileUpdate) (dto.UserProfile, error) {
	r.updateProfileCalls++
	r.lastUpdateInput = input
	r.updateSawTx, _ = ctx.Value(txMarkerKey{}).(bool)
	if r.updateErr != nil {
		return dto.UserProfile{}, r.updateErr
	}
	return r.profile, nil
}

func (r *identityRepoStub) SyncUserSharingMode(ctx context.Context, _ uuid.UUID, mode string) error {
	r.syncSharingCalls++
	r.lastSyncMode = mode
	r.syncSawTx, _ = ctx.Value(txMarkerKey{}).(bool)
	return r.syncErr
}

func (r *identityRepoStub) UpsertDeviceToken(_ context.Context, deviceID, userID uuid.UUID, token, platform string) (dto.DeviceRegistration, error) {
	r.upsertDeviceCalls++
	r.lastUpsertDeviceID = deviceID
	r.lastUpsertUserID = userID
	r.lastUpsertToken = token
	r.lastUpsertPlatform = platform
	if r.upsertErr != nil {
		return dto.DeviceRegistration{}, r.upsertErr
	}
	reg := r.upsertReg
	if reg.ID == uuid.Nil {
		reg.ID = deviceID
	}
	if reg.Platform == "" {
		reg.Platform = platform
	}
	if reg.UpdatedAt.IsZero() {
		reg.UpdatedAt = time.Now().UTC()
	}
	return reg, nil
}

func TestGetProfileValidationAndLookup(t *testing.T) {
	repo := &identityRepoStub{}
	svc := service.NewIdentityServiceWithTransactor(repo, &spyTransactor{}, nil, "", "", false)

	if _, err := svc.GetProfile(t.Context(), uuid.Nil); !errors.Is(err, errx.Unauthorized) {
		t.Fatalf("expected unauthorized for nil user ID, got %v", err)
	}
	if repo.getProfileCalls != 0 {
		t.Fatalf("expected 0 repo calls on nil user ID, got %d", repo.getProfileCalls)
	}

	userID := uuid.New()
	phone := "+6281234567890"
	repo.profile = dto.UserProfile{
		ID:          userID,
		DisplayName: "Rina",
		PhoneE164:   &phone,
		SharingMode: "always",
	}
	got, err := svc.GetProfile(t.Context(), userID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != userID || got.DisplayName != "Rina" || got.PhoneE164 == nil || *got.PhoneE164 != phone || got.EmergencyContact != nil {
		t.Fatalf("unexpected profile: %+v", got)
	}

	repo.getErr = errx.NotFound
	if _, err := svc.GetProfile(t.Context(), userID); !errors.Is(err, errx.NotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestUpdateProfilePartialNullUnicodeAndTransactionSync(t *testing.T) {
	userID := uuid.New()
	t.Run("partial display_name only keeps emergency_contact unset and skips family sync", func(t *testing.T) {
		repo := &identityRepoStub{profile: dto.UserProfile{ID: userID, DisplayName: "Budi", SharingMode: "always"}}
		tx := &spyTransactor{}
		svc := service.NewIdentityServiceWithTransactor(repo, tx, nil, "", "", false)

		got, err := svc.UpdateProfile(t.Context(), userID, dto.UpdateProfileRequest{
			DisplayName: dto.NewOptionalString("  Budi Santoso  "),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.DisplayName != "Budi" || tx.calls != 1 || !repo.updateSawTx {
			t.Fatalf("expected tx execution, got tx=%d sawTx=%v", tx.calls, repo.updateSawTx)
		}
		if repo.lastUpdateInput.DisplayName == nil || *repo.lastUpdateInput.DisplayName != "Budi Santoso" {
			t.Fatalf("expected trimmed display_name, got %v", repo.lastUpdateInput.DisplayName)
		}
		if repo.lastUpdateInput.SetEmergencyContact || repo.lastUpdateInput.SharingMode != nil || repo.syncSharingCalls != 0 {
			t.Fatalf("unexpected extra updates: %+v sync=%d", repo.lastUpdateInput, repo.syncSharingCalls)
		}
	})

	t.Run("explicit null and blank emergency_contact clear to nil", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			req  dto.UpdateProfileRequest
		}{
			{"null", dto.UpdateProfileRequest{EmergencyContact: dto.NullOptionalString()}},
			{"empty", dto.UpdateProfileRequest{EmergencyContact: dto.NewOptionalString("")}},
			{"spaces", dto.UpdateProfileRequest{EmergencyContact: dto.NewOptionalString("   ")}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := &identityRepoStub{profile: dto.UserProfile{ID: userID, DisplayName: "Budi", SharingMode: "always"}}
				svc := service.NewIdentityServiceWithTransactor(repo, &spyTransactor{}, nil, "", "", false)
				if _, err := svc.UpdateProfile(t.Context(), userID, tc.req); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if !repo.lastUpdateInput.SetEmergencyContact || repo.lastUpdateInput.EmergencyContact != nil {
					t.Fatalf("expected SetEmergencyContact=true and nil value, got %+v", repo.lastUpdateInput)
				}
			})
		}
	})

	t.Run("sharing_mode updates users and family_members in same tx", func(t *testing.T) {
		for _, mode := range []string{"always", "emergency_only", "paused"} {
			repo := &identityRepoStub{profile: dto.UserProfile{ID: userID, DisplayName: "Budi", SharingMode: mode}}
			tx := &spyTransactor{}
			svc := service.NewIdentityServiceWithTransactor(repo, tx, nil, "", "", false)
			if _, err := svc.UpdateProfile(t.Context(), userID, dto.UpdateProfileRequest{
				SharingMode: dto.NewOptionalString(mode),
			}); err != nil {
				t.Fatalf("unexpected error for %s: %v", mode, err)
			}
			if repo.syncSharingCalls != 1 || !repo.syncSawTx || repo.lastSyncMode != mode {
				t.Fatalf("expected SyncUserSharingMode(%s) in tx, got calls=%d sawTx=%v mode=%s", mode, repo.syncSharingCalls, repo.syncSawTx, repo.lastSyncMode)
			}
		}
	})

	t.Run("rune boundary validation and errors", func(t *testing.T) {
		maxName := strings.Repeat("é", 100)
		tooLongName := strings.Repeat("é", 101)
		maxContact := strings.Repeat("あ", 140)
		tooLongContact := strings.Repeat("あ", 141)

		repo := &identityRepoStub{profile: dto.UserProfile{ID: userID, DisplayName: maxName, SharingMode: "always"}}
		svc := service.NewIdentityServiceWithTransactor(repo, &spyTransactor{}, nil, "", "", false)
		if _, err := svc.UpdateProfile(t.Context(), userID, dto.UpdateProfileRequest{
			DisplayName:      dto.NewOptionalString(maxName),
			EmergencyContact: dto.NewOptionalString(maxContact),
		}); err != nil {
			t.Fatalf("100/140 rune boundaries should pass, got %v", err)
		}

		for _, tc := range []struct {
			name string
			uid  uuid.UUID
			req  dto.UpdateProfileRequest
			want error
		}{
			{"nil user", uuid.Nil, dto.UpdateProfileRequest{DisplayName: dto.NewOptionalString("A")}, errx.Unauthorized},
			{"empty body", userID, dto.UpdateProfileRequest{}, errx.Invalid("")},
			{"null display_name", userID, dto.UpdateProfileRequest{DisplayName: dto.NullOptionalString()}, errx.Invalid("")},
			{"blank display_name", userID, dto.UpdateProfileRequest{DisplayName: dto.NewOptionalString("   ")}, errx.Invalid("")},
			{"101 rune display_name", userID, dto.UpdateProfileRequest{DisplayName: dto.NewOptionalString(tooLongName)}, errx.Invalid("")},
			{"141 rune emergency_contact", userID, dto.UpdateProfileRequest{EmergencyContact: dto.NewOptionalString(tooLongContact)}, errx.Invalid("")},
			{"nul byte display_name", userID, dto.UpdateProfileRequest{DisplayName: dto.NewOptionalString("Bad\x00Name")}, errx.Invalid("")},
			{"nul-only display_name", userID, dto.UpdateProfileRequest{DisplayName: dto.NewOptionalString(" \x00 ")}, errx.Invalid("")},
			{"invalid utf8 display_name", userID, dto.UpdateProfileRequest{DisplayName: dto.NewOptionalString("Bad\xffName")}, errx.Invalid("")},
			{"nul byte emergency_contact", userID, dto.UpdateProfileRequest{EmergencyContact: dto.NewOptionalString("Ibu\x00112")}, errx.Invalid("")},
			{"nul-only emergency_contact", userID, dto.UpdateProfileRequest{EmergencyContact: dto.NewOptionalString(" \x00 ")}, errx.Invalid("")},
			{"invalid utf8 emergency_contact", userID, dto.UpdateProfileRequest{EmergencyContact: dto.NewOptionalString("Ibu\xff")}, errx.Invalid("")},
			{"null sharing_mode", userID, dto.UpdateProfileRequest{SharingMode: dto.NullOptionalString()}, errx.Invalid("")},
			{"invalid sharing_mode", userID, dto.UpdateProfileRequest{SharingMode: dto.NewOptionalString("off")}, errx.Invalid("")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := &identityRepoStub{}
				tx := &spyTransactor{}
				svc := service.NewIdentityServiceWithTransactor(repo, tx, nil, "", "", false)
				_, err := svc.UpdateProfile(t.Context(), tc.uid, tc.req)
				var wantInvalid errx.Invalid
				if errors.As(tc.want, &wantInvalid) {
					var gotInvalid errx.Invalid
					if !errors.As(err, &gotInvalid) {
						t.Fatalf("expected errx.Invalid, got %v", err)
					}
				} else if !errors.Is(err, tc.want) {
					t.Fatalf("expected %v, got %v", tc.want, err)
				}
				if tx.calls != 0 || repo.updateProfileCalls != 0 {
					t.Fatalf("expected no tx/repo calls on validation error, got tx=%d repo=%d", tx.calls, repo.updateProfileCalls)
				}
			})
		}
	})

	t.Run("sync error propagates and update error skips sync", func(t *testing.T) {
		syncErr := errors.New("sync failed")
		repo := &identityRepoStub{syncErr: syncErr}
		svc := service.NewIdentityServiceWithTransactor(repo, &spyTransactor{}, nil, "", "", false)
		if _, err := svc.UpdateProfile(t.Context(), userID, dto.UpdateProfileRequest{SharingMode: dto.NewOptionalString("paused")}); !errors.Is(err, syncErr) {
			t.Fatalf("expected sync error, got %v", err)
		}

		repo2 := &identityRepoStub{updateErr: errx.NotFound}
		svc2 := service.NewIdentityServiceWithTransactor(repo2, &spyTransactor{}, nil, "", "", false)
		if _, err := svc2.UpdateProfile(t.Context(), userID, dto.UpdateProfileRequest{SharingMode: dto.NewOptionalString("paused")}); !errors.Is(err, errx.NotFound) {
			t.Fatalf("expected update error, got %v", err)
		}
		if repo2.syncSharingCalls != 0 {
			t.Fatalf("expected SyncUserSharingMode skipped when UpdateUserProfile fails")
		}
	})
}

func TestRegisterDeviceValidationAndRepoErrors(t *testing.T) {
	userID := uuid.New()
	for _, platform := range []string{"android", "ios", "web"} {
		repo := &identityRepoStub{}
		svc := service.NewIdentityServiceWithTransactor(repo, &spyTransactor{}, nil, "", "", false)
		got, err := svc.RegisterDevice(t.Context(), userID, dto.RegisterDeviceRequest{
			Token:    "  fcm-token-123  ",
			Platform: platform,
		})
		if err != nil {
			t.Fatalf("unexpected error for %s: %v", platform, err)
		}
		if got.Platform != platform || got.ID == uuid.Nil || repo.lastUpsertToken != "fcm-token-123" || repo.lastUpsertUserID != userID {
			t.Fatalf("unexpected registration: got=%+v repoToken=%q", got, repo.lastUpsertToken)
		}
	}

	maxToken := strings.Repeat("é", 4096)
	repoMax := &identityRepoStub{}
	svcMax := service.NewIdentityServiceWithTransactor(repoMax, &spyTransactor{}, nil, "", "", false)
	if got, err := svcMax.RegisterDevice(t.Context(), userID, dto.RegisterDeviceRequest{
		Token:    maxToken,
		Platform: "android",
	}); err != nil || got.Platform != "android" || repoMax.lastUpsertToken != maxToken {
		t.Fatalf("4096 multi-byte rune token should pass, got=%+v err=%v", got, err)
	}

	for _, tc := range []struct {
		name string
		uid  uuid.UUID
		req  dto.RegisterDeviceRequest
		want error
	}{
		{"nil user", uuid.Nil, dto.RegisterDeviceRequest{Token: "abc", Platform: "android"}, errx.Unauthorized},
		{"empty token", userID, dto.RegisterDeviceRequest{Token: "   ", Platform: "android"}, errx.Invalid("")},
		{"too long token", userID, dto.RegisterDeviceRequest{Token: strings.Repeat("a", 4097), Platform: "android"}, errx.Invalid("")},
		{"4097 multi-byte runes token", userID, dto.RegisterDeviceRequest{Token: strings.Repeat("é", 4097), Platform: "android"}, errx.Invalid("")},
		{"nul byte token", userID, dto.RegisterDeviceRequest{Token: "abc\x00def", Platform: "android"}, errx.Invalid("")},
		{"nul-only token", userID, dto.RegisterDeviceRequest{Token: " \x00 ", Platform: "android"}, errx.Invalid("")},
		{"invalid utf8 token", userID, dto.RegisterDeviceRequest{Token: "abc\xff", Platform: "android"}, errx.Invalid("")},
		{"invalid platform windows", userID, dto.RegisterDeviceRequest{Token: "abc", Platform: "windows"}, errx.Invalid("")},
		{"uppercase platform", userID, dto.RegisterDeviceRequest{Token: "abc", Platform: "ANDROID"}, errx.Invalid("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &identityRepoStub{}
			svc := service.NewIdentityServiceWithTransactor(repo, &spyTransactor{}, nil, "", "", false)
			_, err := svc.RegisterDevice(t.Context(), tc.uid, tc.req)
			var wantInvalid errx.Invalid
			if errors.As(tc.want, &wantInvalid) {
				var gotInvalid errx.Invalid
				if !errors.As(err, &gotInvalid) {
					t.Fatalf("expected errx.Invalid, got %v", err)
				}
			} else if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
			if repo.upsertDeviceCalls != 0 {
				t.Fatalf("expected 0 repo calls on invalid device registration")
			}
		})
	}

	repo := &identityRepoStub{upsertErr: errx.Unauthorized}
	svc := service.NewIdentityServiceWithTransactor(repo, &spyTransactor{}, nil, "", "", false)
	if _, err := svc.RegisterDevice(t.Context(), userID, dto.RegisterDeviceRequest{Token: "abc", Platform: "ios"}); !errors.Is(err, errx.Unauthorized) {
		t.Fatalf("expected unauthorized from repo FK violation, got %v", err)
	}
}

func TestOptionalStringJSONDistinguishesOmittedNullAndEmpty(t *testing.T) {
	var omitted dto.UpdateProfileRequest
	if err := json.Unmarshal([]byte(`{}`), &omitted); err != nil {
		t.Fatal(err)
	}
	if omitted.DisplayName.Set || omitted.EmergencyContact.Set || omitted.SharingMode.Set {
		t.Fatalf("expected all fields unset, got %+v", omitted)
	}

	var cleared dto.UpdateProfileRequest
	if err := json.Unmarshal([]byte(`{"display_name":"Ayu","emergency_contact":null}`), &cleared); err != nil {
		t.Fatal(err)
	}
	if !cleared.DisplayName.Set || cleared.DisplayName.Value == nil || *cleared.DisplayName.Value != "Ayu" {
		t.Fatalf("unexpected display_name: %+v", cleared.DisplayName)
	}
	if !cleared.EmergencyContact.Set || cleared.EmergencyContact.Value != nil {
		t.Fatalf("expected explicit null emergency_contact, got %+v", cleared.EmergencyContact)
	}
	if cleared.SharingMode.Set {
		t.Fatalf("expected omitted sharing_mode")
	}

	var badType dto.UpdateProfileRequest
	if err := json.Unmarshal([]byte(`{"display_name":123}`), &badType); err == nil {
		t.Fatal("expected unmarshal error for non-string display_name")
	}
}
