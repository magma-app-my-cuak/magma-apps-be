package family_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/family/service"
)

type txCtxKey struct{}

type spyTxRunner struct {
	calls int
}

func (s *spyTxRunner) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	s.calls++
	return fn(context.WithValue(ctx, txCtxKey{}, true))
}

type familyRepositoryStub struct {
	contracts.FamilyRepository
	userID  uuid.UUID
	members []dto.FamilyMember
}

func (r familyRepositoryStub) GetFamilyMembers(_ context.Context, userID, _ uuid.UUID, _ string) ([]dto.FamilyMember, error) {
	if userID != r.userID {
		return nil, nil
	}
	return r.members, nil
}

func TestFamilyMapChecksMembershipAndSOSTakesPriority(t *testing.T) {
	userID, familyID := uuid.New(), uuid.New()
	checkInAt := time.Now().Add(-time.Hour)
	recordedAt := time.Now().Add(-2 * time.Hour)
	familyService := service.NewFamilyService(familyRepositoryStub{userID: userID, members: []dto.FamilyMember{
		{UserID: userID, SOSActive: true, CheckInAt: &checkInAt, RecordedAt: &recordedAt},
	}})
	members, err := familyService.GetFamilyMap(t.Context(), userID, familyID, "")
	if err != nil || len(members) != 1 || members[0].SafetyStatus != "sos" || members[0].LocationFreshness != "stale" {
		t.Fatalf("unexpected family member state: %v, %v", members, err)
	}
	if _, err := familyService.GetFamilyMap(t.Context(), uuid.New(), familyID, ""); !errors.Is(err, errx.Forbidden) {
		t.Fatalf("expected forbidden outside the family, got %v", err)
	}
}

type familyRepoMock struct {
	contracts.FamilyRepository

	families        []dto.Family
	familyExists    map[uuid.UUID]bool
	familyDetails   map[uuid.UUID]dto.FamilyDetail
	familyLookup    map[string]dto.FamilyLookup
	memberRoles     map[uuid.UUID]map[uuid.UUID]string
	memberSummaries map[uuid.UUID][]dto.FamilyMemberSummary
	places          map[uuid.UUID][]dto.FamilyPlace
	pingActors      map[uuid.UUID]map[uuid.UUID]dto.PingActorContext
	timeline        map[uuid.UUID][]dto.TimelineRecord

	createFamilyFailuresRemaining int
	rotateFailuresRemaining       int
	insertMemberErr               error
	deletePlaceErr                error

	createSawTx       bool
	rotateSawTx       bool
	lockSawTx         bool
	pingSawTx         bool
	createdCodes      []string
	insertedRole      string
	updatedRole       string
	deletedMemberID   uuid.UUID
	lastPlaceCreated  dto.FamilyPlace
	lastOutboxType    string
	lastOutboxPayload []byte
	outboxCalls       int
	lastTimelineLimit int
}

func newFamilyRepoMock() *familyRepoMock {
	return &familyRepoMock{
		familyExists:    make(map[uuid.UUID]bool),
		familyDetails:   make(map[uuid.UUID]dto.FamilyDetail),
		familyLookup:    make(map[string]dto.FamilyLookup),
		memberRoles:     make(map[uuid.UUID]map[uuid.UUID]string),
		memberSummaries: make(map[uuid.UUID][]dto.FamilyMemberSummary),
		places:          make(map[uuid.UUID][]dto.FamilyPlace),
		pingActors:      make(map[uuid.UUID]map[uuid.UUID]dto.PingActorContext),
		timeline:        make(map[uuid.UUID][]dto.TimelineRecord),
	}
}

func (m *familyRepoMock) ListFamilies(context.Context, uuid.UUID) ([]dto.Family, error) {
	return m.families, nil
}

func (m *familyRepoMock) CreateFamily(ctx context.Context, id uuid.UUID, name, inviteCode string, inviteExpiresAt time.Time, _ uuid.UUID) (dto.FamilyCreated, error) {
	m.createSawTx, _ = ctx.Value(txCtxKey{}).(bool)
	m.createdCodes = append(m.createdCodes, inviteCode)
	if m.createFamilyFailuresRemaining > 0 {
		m.createFamilyFailuresRemaining--
		return dto.FamilyCreated{}, &pgconn.PgError{Code: "23505"}
	}
	return dto.FamilyCreated{
		ID:              id,
		Name:            name,
		Role:            "coordinator",
		InviteCode:      inviteCode,
		InviteExpiresAt: &inviteExpiresAt,
	}, nil
}

func (m *familyRepoMock) InsertFamilyMemberFromUser(_ context.Context, familyID, userID uuid.UUID, role string) error {
	if m.insertMemberErr != nil {
		return m.insertMemberErr
	}
	m.insertedRole = role
	if m.memberRoles[familyID] == nil {
		m.memberRoles[familyID] = make(map[uuid.UUID]string)
	}
	m.memberRoles[familyID][userID] = role
	return nil
}

func (m *familyRepoMock) GetFamilyByInviteCode(_ context.Context, inviteCode string) (dto.FamilyLookup, error) {
	f, ok := m.familyLookup[inviteCode]
	if !ok {
		return dto.FamilyLookup{}, errx.NotFound
	}
	return f, nil
}

func (m *familyRepoMock) FamilyExists(_ context.Context, familyID uuid.UUID) (bool, error) {
	return m.familyExists[familyID], nil
}

func (m *familyRepoMock) IsFamilyMember(_ context.Context, familyID, userID uuid.UUID) (bool, error) {
	_, ok := m.memberRoles[familyID][userID]
	return ok, nil
}

func (m *familyRepoMock) GetFamilyMemberRole(_ context.Context, familyID, userID uuid.UUID) (string, error) {
	role, ok := m.memberRoles[familyID][userID]
	if !ok {
		return "", errx.Forbidden
	}
	return role, nil
}

func (m *familyRepoMock) GetFamilyDetail(_ context.Context, familyID uuid.UUID) (dto.FamilyDetail, error) {
	detail, ok := m.familyDetails[familyID]
	if !ok {
		return dto.FamilyDetail{}, errx.NotFound
	}
	return detail, nil
}

func (m *familyRepoMock) ListFamilyMembersSummary(_ context.Context, familyID uuid.UUID) ([]dto.FamilyMemberSummary, error) {
	return m.memberSummaries[familyID], nil
}

func (m *familyRepoMock) LockFamilyMembers(ctx context.Context, familyID uuid.UUID) ([]dto.FamilyMemberLockRow, error) {
	m.lockSawTx, _ = ctx.Value(txCtxKey{}).(bool)
	rows := []dto.FamilyMemberLockRow{}
	for uid, role := range m.memberRoles[familyID] {
		rows = append(rows, dto.FamilyMemberLockRow{UserID: uid, Role: role})
	}
	return rows, nil
}

func (m *familyRepoMock) RotateInviteCode(ctx context.Context, _ uuid.UUID, inviteCode string, inviteExpiresAt time.Time) (dto.InviteCode, error) {
	m.rotateSawTx, _ = ctx.Value(txCtxKey{}).(bool)
	m.createdCodes = append(m.createdCodes, inviteCode)
	if m.rotateFailuresRemaining > 0 {
		m.rotateFailuresRemaining--
		return dto.InviteCode{}, &pgconn.PgError{Code: "23505"}
	}
	return dto.InviteCode{InviteCode: inviteCode, InviteExpiresAt: inviteExpiresAt}, nil
}

func (m *familyRepoMock) UpdateMemberRole(_ context.Context, familyID, userID uuid.UUID, role string) (dto.FamilyMemberRole, error) {
	m.updatedRole = role
	m.memberRoles[familyID][userID] = role
	return dto.FamilyMemberRole{FamilyID: familyID, UserID: userID, Role: role}, nil
}

func (m *familyRepoMock) DeleteFamilyMember(_ context.Context, familyID, userID uuid.UUID) error {
	m.deletedMemberID = userID
	delete(m.memberRoles[familyID], userID)
	return nil
}

func (m *familyRepoMock) ListPlaces(_ context.Context, familyID uuid.UUID) ([]dto.FamilyPlace, error) {
	return m.places[familyID], nil
}

func (m *familyRepoMock) CreatePlace(_ context.Context, place dto.FamilyPlace) (dto.FamilyPlace, error) {
	place.CreatedAt = time.Date(2026, 12, 12, 10, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	m.lastPlaceCreated = place
	return place, nil
}

func (m *familyRepoMock) DeletePlace(_ context.Context, _ uuid.UUID, _ uuid.UUID) error {
	return m.deletePlaceErr
}

func (m *familyRepoMock) GetPingActorContext(ctx context.Context, familyID, userID uuid.UUID) (dto.PingActorContext, error) {
	m.pingSawTx, _ = ctx.Value(txCtxKey{}).(bool)
	actorCtx, ok := m.pingActors[familyID][userID]
	if !ok {
		return dto.PingActorContext{}, errx.Forbidden
	}
	return actorCtx, nil
}

func (m *familyRepoMock) CreatePing(_ context.Context, id, familyID, senderID uuid.UUID, targetUserID *uuid.UUID, message *string) (dto.FamilyPing, error) {
	return dto.FamilyPing{
		ID:           id,
		FamilyID:     familyID,
		SenderID:     senderID,
		TargetUserID: targetUserID,
		Message:      message,
		CreatedAt:    time.Date(2026, 12, 12, 11, 0, 0, 0, time.FixedZone("WIB", 7*3600)),
	}, nil
}

func (m *familyRepoMock) EnqueueNotificationOutbox(_ context.Context, _ uuid.UUID, eventType string, _ uuid.UUID, _ uuid.UUID, payload []byte) error {
	m.outboxCalls++
	m.lastOutboxType = eventType
	m.lastOutboxPayload = payload
	return nil
}

func (m *familyRepoMock) ListTimelineRecords(_ context.Context, familyID uuid.UUID, limit int) ([]dto.TimelineRecord, error) {
	m.lastTimelineLimit = limit
	return m.timeline[familyID], nil
}

func assertValidInviteCode(t *testing.T, code string) {
	t.Helper()
	const allowed = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	if len(code) != 8 {
		t.Fatalf("invite code %q length = %d, want 8", code, len(code))
	}
	for i := 0; i < len(code); i++ {
		if !strings.ContainsRune(allowed, rune(code[i])) {
			t.Fatalf("invite code %q contains disallowed char %q", code, code[i])
		}
	}
}

func TestCreateFamilyCSPRNGRetryAndRoleCoordinator(t *testing.T) {
	repo := newFamilyRepoMock()
	repo.createFamilyFailuresRemaining = 3
	tx := &spyTxRunner{}
	svc := service.NewFamilyServiceWithTransactor(repo, tx)
	userID := uuid.New()

	if _, err := svc.CreateFamily(t.Context(), userID, dto.CreateFamilyRequest{Name: "   "}); !errors.Is(err, errx.Invalid("family name must be between 1 and 100 characters")) {
		t.Fatalf("expected 422 invalid on blank name, got %v", err)
	}

	created, err := svc.CreateFamily(t.Context(), userID, dto.CreateFamilyRequest{Name: "  Keluarga Nusantara  "})
	if err != nil {
		t.Fatalf("CreateFamily failed: %v", err)
	}
	if !repo.createSawTx || tx.calls != 1 {
		t.Fatalf("expected CreateFamily inside tx (calls=%d, sawTx=%v)", tx.calls, repo.createSawTx)
	}
	if len(repo.createdCodes) != 4 {
		t.Fatalf("expected 4 invite code attempts (3 collisions + 1 success), got %d", len(repo.createdCodes))
	}
	for _, code := range repo.createdCodes {
		assertValidInviteCode(t, code)
	}
	if created.Name != "Keluarga Nusantara" || created.Role != "coordinator" || repo.insertedRole != "coordinator" {
		t.Fatalf("unexpected created family: %+v, insertedRole=%q", created, repo.insertedRole)
	}
	if created.InviteExpiresAt == nil || created.InviteExpiresAt.Location() != time.UTC {
		t.Fatalf("expected UTC InviteExpiresAt, got %v", created.InviteExpiresAt)
	}

	// Exhausting all 5 attempts returns the collision error.
	repo2 := newFamilyRepoMock()
	repo2.createFamilyFailuresRemaining = 5
	svc2 := service.NewFamilyServiceWithTransactor(repo2, &spyTxRunner{})
	if _, err := svc2.CreateFamily(t.Context(), userID, dto.CreateFamilyRequest{Name: "Test"}); err == nil {
		t.Fatal("expected error after 5 unique collisions")
	}
	if len(repo2.createdCodes) != 5 {
		t.Fatalf("expected 5 attempts, got %d", len(repo2.createdCodes))
	}
}

func TestJoinFamilyValidationExpiryAndConflict(t *testing.T) {
	repo := newFamilyRepoMock()
	svc := service.NewFamilyServiceWithTransactor(repo, &spyTxRunner{})
	familyID := uuid.New()
	userID := uuid.New()
	future := time.Now().UTC().Add(24 * time.Hour)
	past := time.Now().UTC().Add(-time.Minute)

	repo.familyLookup["VALID234"] = dto.FamilyLookup{ID: familyID, Name: "Keluarga A", InviteCode: "VALID234", InviteExpiresAt: &future}
	repo.familyLookup["EXPIR234"] = dto.FamilyLookup{ID: uuid.New(), Name: "Keluarga B", InviteCode: "EXPIR234", InviteExpiresAt: &past}

	if _, err := svc.JoinFamily(t.Context(), userID, dto.JoinFamilyRequest{InviteCode: "ab"}); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected invalid error for short code, got %v", err)
	}
	if _, err := svc.JoinFamily(t.Context(), userID, dto.JoinFamilyRequest{InviteCode: "ZZZZ9999"}); !errors.Is(err, errx.NotFound) {
		t.Fatalf("expected NotFound, got %v", err)
	}
	if _, err := svc.JoinFamily(t.Context(), userID, dto.JoinFamilyRequest{InviteCode: "expir234"}); !errors.Is(err, fiber.ErrConflict) {
		t.Fatalf("expected ErrConflict for expired code, got %v", err)
	}

	joined, err := svc.JoinFamily(t.Context(), userID, dto.JoinFamilyRequest{InviteCode: "  valid234 "})
	if err != nil {
		t.Fatalf("JoinFamily failed: %v", err)
	}
	if joined.ID != familyID || joined.Name != "Keluarga A" || joined.Role != "member" {
		t.Fatalf("unexpected join response: %+v", joined)
	}

	if _, err := svc.JoinFamily(t.Context(), userID, dto.JoinFamilyRequest{InviteCode: "VALID234"}); !errors.Is(err, fiber.ErrConflict) {
		t.Fatalf("expected ErrConflict when already member, got %v", err)
	}
}

func TestGetFamilyRotateAndCoordinatorLocks(t *testing.T) {
	repo := newFamilyRepoMock()
	svc := service.NewFamilyServiceWithTransactor(repo, &spyTxRunner{})
	familyID := uuid.New()
	coord1, coord2, member1, outsider := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	joinedLocal := time.Date(2026, 12, 12, 12, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	expLocal := time.Date(2026, 12, 19, 12, 0, 0, 0, time.FixedZone("WIB", 7*3600))

	repo.familyExists[familyID] = true
	repo.familyDetails[familyID] = dto.FamilyDetail{ID: familyID, Name: "Tim Inti", InviteCode: "ABCD2345", InviteExpiresAt: &expLocal}
	repo.memberRoles[familyID] = map[uuid.UUID]string{
		coord1:  "coordinator",
		member1: "member",
	}
	repo.memberSummaries[familyID] = []dto.FamilyMemberSummary{
		{UserID: coord1, DisplayName: "Andi", Role: "coordinator", SharingMode: "always", JoinedAt: joinedLocal},
		{UserID: member1, DisplayName: "Budi", Role: "member", SharingMode: "paused", JoinedAt: joinedLocal},
	}

	if _, err := svc.GetFamily(t.Context(), outsider, uuid.New()); !errors.Is(err, errx.NotFound) {
		t.Fatalf("expected NotFound, got %v", err)
	}
	if _, err := svc.GetFamily(t.Context(), outsider, familyID); !errors.Is(err, errx.Forbidden) {
		t.Fatalf("expected Forbidden for outsider, got %v", err)
	}
	detail, err := svc.GetFamily(t.Context(), member1, familyID)
	if err != nil || len(detail.Members) != 2 || detail.Members[0].JoinedAt.Location() != time.UTC || detail.InviteExpiresAt.Location() != time.UTC {
		t.Fatalf("unexpected GetFamily detail: %+v, err=%v", detail, err)
	}

	// RotateInvite: member forbidden, coordinator retries on collision.
	if _, err := svc.RotateInvite(t.Context(), member1, familyID); !errors.Is(err, errx.Forbidden) {
		t.Fatalf("expected Forbidden for member rotate, got %v", err)
	}
	repo.rotateFailuresRemaining = 1
	rotated, err := svc.RotateInvite(t.Context(), coord1, familyID)
	if err != nil || !repo.rotateSawTx || rotated.InviteExpiresAt.Location() != time.UTC {
		t.Fatalf("RotateInvite failed: %+v, err=%v", rotated, err)
	}
	assertValidInviteCode(t, rotated.InviteCode)

	// UpdateMemberRole: invalid role, non-coordinator forbidden, last coordinator demote blocked (409).
	if _, err := svc.UpdateMemberRole(t.Context(), coord1, familyID, member1, dto.UpdateMemberRoleRequest{Role: "owner"}); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected Invalid role error, got %v", err)
	}
	if _, err := svc.UpdateMemberRole(t.Context(), member1, familyID, coord1, dto.UpdateMemberRoleRequest{Role: "member"}); !errors.Is(err, errx.Forbidden) {
		t.Fatalf("expected Forbidden for member updating role, got %v", err)
	}
	if _, err := svc.UpdateMemberRole(t.Context(), coord1, familyID, coord1, dto.UpdateMemberRoleRequest{Role: "member"}); !errors.Is(err, fiber.ErrConflict) || !repo.lockSawTx {
		t.Fatalf("expected ErrConflict + lock inside tx when demoting last coordinator, got err=%v lockSawTx=%v", err, repo.lockSawTx)
	}
	if _, err := svc.UpdateMemberRole(t.Context(), coord1, familyID, outsider, dto.UpdateMemberRoleRequest{Role: "coordinator"}); !errors.Is(err, errx.NotFound) {
		t.Fatalf("expected NotFound for non-member target, got %v", err)
	}

	// Promote member1 -> coord2 role, then coord1 can demote or self-leave.
	if _, err := svc.UpdateMemberRole(t.Context(), coord1, familyID, member1, dto.UpdateMemberRoleRequest{Role: "coordinator"}); err != nil {
		t.Fatalf("failed promoting member: %v", err)
	}
	repo.memberRoles[familyID][coord2] = "coordinator"

	// RemoveMember: member cannot kick someone else, last coordinator cannot leave.
	member2 := uuid.New()
	repo.memberRoles[familyID][member2] = "member"
	if _, err := svc.RemoveMember(t.Context(), member2, familyID, coord1); !errors.Is(err, errx.Forbidden) {
		t.Fatalf("expected Forbidden when member removes coordinator, got %v", err)
	}
	// Self-leave works for member2.
	if st, err := svc.RemoveMember(t.Context(), member2, familyID, member2); err != nil || st.Status != "deleted" {
		t.Fatalf("expected member self-leave success, got %+v, err=%v", st, err)
	}
	// Reduce to single coordinator and verify self-leave blocked with 409.
	delete(repo.memberRoles[familyID], coord2)
	delete(repo.memberRoles[familyID], member1)
	if _, err := svc.RemoveMember(t.Context(), coord1, familyID, coord1); !errors.Is(err, fiber.ErrConflict) {
		t.Fatalf("expected ErrConflict when last coordinator self-leaves, got %v", err)
	}
}

func TestPlacesPingOutboxAndTimeline(t *testing.T) {
	repo := newFamilyRepoMock()
	svc := service.NewFamilyServiceWithTransactor(repo, &spyTxRunner{})
	familyID := uuid.New()
	senderID, targetID, outsider := uuid.New(), uuid.New(), uuid.New()
	repo.memberRoles[familyID] = map[uuid.UUID]string{senderID: "coordinator", targetID: "member"}
	repo.pingActors[familyID] = map[uuid.UUID]dto.PingActorContext{
		senderID: {FamilyName: "Keluarga Merapi", ActorName: "Siti"},
	}

	lat, lng := -7.7956, 110.3695
	blankAddr := "   "
	badRadius := 50001.0
	if _, err := svc.CreatePlace(t.Context(), senderID, familyID, dto.CreatePlaceRequest{
		Name: "Posko", Category: "invalid_cat", Lat: &lat, Lng: &lng,
	}); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected invalid category error, got %v", err)
	}
	if _, err := svc.CreatePlace(t.Context(), senderID, familyID, dto.CreatePlaceRequest{
		Name: "Posko", Category: "assembly_point", Lat: &lat, Lng: &lng, RadiusM: &badRadius,
	}); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected invalid radius error, got %v", err)
	}
	if _, err := svc.CreatePlace(t.Context(), outsider, familyID, dto.CreatePlaceRequest{
		Name: "Posko", Category: "assembly_point", Lat: &lat, Lng: &lng,
	}); !errors.Is(err, errx.Forbidden) {
		t.Fatalf("expected Forbidden for outsider CreatePlace, got %v", err)
	}

	place, err := svc.CreatePlace(t.Context(), senderID, familyID, dto.CreatePlaceRequest{
		Name: "  Titik Kumpul Balai Desa  ", Category: "assembly_point", Address: &blankAddr, Lat: &lat, Lng: &lng,
	})
	if err != nil {
		t.Fatalf("CreatePlace failed: %v", err)
	}
	if place.Name != "Titik Kumpul Balai Desa" || place.Address != nil || place.RadiusM != 100 || place.CreatedAt.Location() != time.UTC {
		t.Fatalf("unexpected place created: %+v", place)
	}

	repo.deletePlaceErr = errx.NotFound
	if _, err := svc.DeletePlace(t.Context(), senderID, familyID, uuid.New()); !errors.Is(err, errx.NotFound) {
		t.Fatalf("expected NotFound on missing place, got %v", err)
	}
	repo.deletePlaceErr = nil
	if st, err := svc.DeletePlace(t.Context(), senderID, familyID, place.ID); err != nil || st.Status != "deleted" {
		t.Fatalf("expected deleted status, got %+v, %v", st, err)
	}

	// CreatePing: 141 runes rejected, 140 multi-byte runes allowed, non-member target -> 404, outbox JSON verified.
	tooLong := strings.Repeat("🙏", 141)
	if _, err := svc.CreatePing(t.Context(), senderID, familyID, dto.CreatePingRequest{Message: &tooLong}); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected invalid for >140 runes, got %v", err)
	}
	nilUUID := uuid.Nil
	if _, err := svc.CreatePing(t.Context(), senderID, familyID, dto.CreatePingRequest{TargetUserID: &nilUUID}); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected invalid for nil target_user_id, got %v", err)
	}
	if _, err := svc.CreatePing(t.Context(), senderID, familyID, dto.CreatePingRequest{TargetUserID: &outsider}); !errors.Is(err, errx.NotFound) {
		t.Fatalf("expected NotFound when target not in family, got %v", err)
	}

	msg := strings.Repeat("🙏", 140)
	ping, err := svc.CreatePing(t.Context(), senderID, familyID, dto.CreatePingRequest{TargetUserID: &targetID, Message: &msg})
	if err != nil || !repo.pingSawTx || repo.outboxCalls != 1 || repo.lastOutboxType != "family_ping" {
		t.Fatalf("CreatePing failed: ping=%+v err=%v outboxCalls=%d", ping, err, repo.outboxCalls)
	}
	var outbox map[string]any
	if err := json.Unmarshal(repo.lastOutboxPayload, &outbox); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ping_id", "family_id", "family_name", "actor_user_id", "actor_name", "target_user_id", "message"} {
		if _, ok := outbox[key]; !ok {
			t.Fatalf("missing outbox key %q in %v", key, outbox)
		}
	}
	if outbox["family_name"] != "Keluarga Merapi" || outbox["actor_name"] != "Siti" || outbox["message"] != msg {
		t.Fatalf("unexpected outbox payload: %v", outbox)
	}

	// Timeline: limit bounds, membership guard, all 5 event types, distinct sos_resolved ID.
	if _, err := svc.GetTimeline(t.Context(), senderID, familyID, 0); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected invalid for limit=0, got %v", err)
	}
	if _, err := svc.GetTimeline(t.Context(), senderID, familyID, 101); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected invalid for limit=101, got %v", err)
	}
	if _, err := svc.GetTimeline(t.Context(), outsider, familyID, 50); !errors.Is(err, errx.Forbidden) {
		t.Fatalf("expected Forbidden for outsider GetTimeline, got %v", err)
	}

	sosID := uuid.New()
	placeName, placeCat := "Posko Utama", "assembly_point"
	targetName, subjName, pingMsg, checkinMsg := "Budi", "Andi", "Apakah aman?", "Sudah di posko"
	ts := time.Date(2026, 12, 12, 12, 30, 0, 0, time.FixedZone("WIB", 7*3600))
	repo.timeline[familyID] = []dto.TimelineRecord{
		{ID: sosID, Type: "sos_resolved", ActorName: "Koordinator Keluarga", SubjectUserID: &targetID, SubjectName: &subjName, Lat: &lat, Lng: &lng, CreatedAt: ts},
		{ID: sosID, Type: "sos", ActorUserID: &targetID, ActorName: subjName, Lat: &lat, Lng: &lng, CreatedAt: ts.Add(-time.Minute)},
		{ID: uuid.New(), Type: "checkin", ActorUserID: &targetID, ActorName: targetName, Message: &checkinMsg, CreatedAt: ts.Add(-2 * time.Minute)},
		{ID: uuid.New(), Type: "ping", ActorUserID: &senderID, ActorName: "Siti", TargetUserID: &targetID, TargetName: &targetName, Message: &pingMsg, CreatedAt: ts.Add(-3 * time.Minute)},
		{ID: uuid.New(), Type: "place_added", ActorUserID: &senderID, ActorName: "Siti", PlaceName: &placeName, PlaceCategory: &placeCat, Lat: &lat, Lng: &lng, CreatedAt: ts.Add(-4 * time.Minute)},
	}
	events, err := svc.GetTimeline(t.Context(), senderID, familyID, 25)
	if err != nil || repo.lastTimelineLimit != 25 || len(events) != 5 {
		t.Fatalf("GetTimeline failed: len=%d limit=%d err=%v", len(events), repo.lastTimelineLimit, err)
	}
	if events[0].ID == events[1].ID || events[0].ID != uuid.NewSHA1(sosID, []byte("sos_resolved")) {
		t.Fatalf("expected distinct deterministic UUID for sos_resolved: resolved=%s sos=%s", events[0].ID, events[1].ID)
	}
	if events[0].Metadata["sos_id"] != sosID {
		t.Fatalf("expected sos_id in sos_resolved metadata, got %+v", events[0].Metadata)
	}
	for i, ev := range events {
		if ev.CreatedAt.Location() != time.UTC || ev.Summary == "" {
			t.Fatalf("event %d missing UTC or summary: %+v", i, ev)
		}
	}
}

func TestListFamiliesNormalizesNilSliceToEmptySlice(t *testing.T) {
	repo := newFamilyRepoMock()
	repo.families = nil
	svc := service.NewFamilyServiceWithTransactor(repo, &spyTxRunner{})

	got, err := svc.ListFamilies(t.Context(), uuid.New())
	if err != nil {
		t.Fatalf("ListFamilies failed: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", got)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != "[]" {
		t.Fatalf("expected JSON [], got %s", encoded)
	}
}
