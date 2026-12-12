package safety_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/safety/service"
)

type txCtxKey struct{}

type spyTxRunner struct {
	calls int
}

func (s *spyTxRunner) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	s.calls++
	return fn(context.WithValue(ctx, txCtxKey{}, true))
}

type safetyOutboxRow struct {
	ID          uuid.UUID
	EventType   string
	FamilyID    uuid.UUID
	ActorUserID uuid.UUID
	Payload     []byte
}

type safetyRepoMock struct {
	mutations       map[string]struct{ hash, resp []byte }
	actorContexts   map[uuid.UUID]map[uuid.UUID]dto.SOSActorContext
	activeSOS       map[string]dto.SafetyEvent
	createSOSCalls  int
	outboxRows      []safetyOutboxRow
	sawTxOnCreate   bool
	enqueueErr      error
	lockMemberErr   error
	lockResolveErr  error
}

func newSafetyRepoMock() *safetyRepoMock {
	return &safetyRepoMock{
		mutations:     make(map[string]struct{ hash, resp []byte }),
		actorContexts: make(map[uuid.UUID]map[uuid.UUID]dto.SOSActorContext),
		activeSOS:     make(map[string]dto.SafetyEvent),
	}
}

func (m *safetyRepoMock) LockFamilyMember(context.Context, uuid.UUID, uuid.UUID) error {
	return m.lockMemberErr
}

func (m *safetyRepoMock) LockResolvableSOS(context.Context, uuid.UUID, uuid.UUID) error {
	return m.lockResolveErr
}

func (m *safetyRepoMock) CreateCheckIn(_ context.Context, id, familyID, userID uuid.UUID, _ dto.CheckInRequest) (dto.SafetyEvent, error) {
	return dto.SafetyEvent{
		ID:        id,
		FamilyID:  familyID,
		UserID:    userID,
		CreatedAt: time.Date(2026, 12, 12, 10, 0, 0, 0, time.FixedZone("WIB", 7*3600)),
	}, nil
}

func (m *safetyRepoMock) CreateSOS(ctx context.Context, id, familyID, userID uuid.UUID, _ dto.Point) (dto.SafetyEvent, bool, error) {
	m.sawTxOnCreate, _ = ctx.Value(txCtxKey{}).(bool)
	m.createSOSCalls++
	k := familyID.String() + ":" + userID.String()
	if existing, ok := m.activeSOS[k]; ok {
		return existing, false, nil
	}
	ev := dto.SafetyEvent{
		ID:        id,
		FamilyID:  familyID,
		UserID:    userID,
		CreatedAt: time.Date(2026, 12, 12, 10, 0, 0, 0, time.FixedZone("WIB", 7*3600)),
	}
	m.activeSOS[k] = ev
	return ev, true, nil
}

func (m *safetyRepoMock) GetSOSActorContext(_ context.Context, familyID, userID uuid.UUID) (dto.SOSActorContext, error) {
	ctx, ok := m.actorContexts[familyID][userID]
	if !ok {
		return dto.SOSActorContext{}, errx.Forbidden
	}
	return ctx, nil
}

func (m *safetyRepoMock) EnqueueNotificationOutbox(_ context.Context, id uuid.UUID, eventType string, familyID, actorUserID uuid.UUID, payload []byte) error {
	if m.enqueueErr != nil {
		return m.enqueueErr
	}
	m.outboxRows = append(m.outboxRows, safetyOutboxRow{
		ID:          id,
		EventType:   eventType,
		FamilyID:    familyID,
		ActorUserID: actorUserID,
		Payload:     payload,
	})
	return nil
}

func (m *safetyRepoMock) ResolveSOS(_ context.Context, sosID uuid.UUID) (dto.SafetyEvent, error) {
	now := time.Now().UTC()
	return dto.SafetyEvent{ID: sosID, CreatedAt: now, ResolvedAt: &now}, nil
}

func (m *safetyRepoMock) GetOrReserveMutation(_ context.Context, userID uuid.UUID, op, key string, hash []byte) ([]byte, error) {
	mk := userID.String() + "|" + op + "|" + key
	rec, ok := m.mutations[mk]
	if !ok {
		m.mutations[mk] = struct{ hash, resp []byte }{hash: append([]byte(nil), hash...)}
		return nil, nil
	}
	if string(rec.hash) != string(hash) {
		return nil, errx.Conflict
	}
	return rec.resp, nil
}

func (m *safetyRepoMock) SaveMutationResponse(_ context.Context, userID uuid.UUID, op, key string, res []byte) error {
	mk := userID.String() + "|" + op + "|" + key
	rec := m.mutations[mk]
	rec.resp = append([]byte(nil), res...)
	m.mutations[mk] = rec
	return nil
}

func TestStartSOSEnqueuesOutboxOnlyOnNewActiveSOS(t *testing.T) {
	repo := newSafetyRepoMock()
	tx := &spyTxRunner{}
	svc := service.NewSafetyServiceWithTransactor(repo, tx)

	familyID := uuid.New()
	userID := uuid.New()
	repo.actorContexts[familyID] = map[uuid.UUID]dto.SOSActorContext{
		userID: {FamilyName: "Keluarga Merapi", ActorName: "Andi"},
	}

	lat, lng := -7.7956, 110.3695
	ev1, err := svc.StartSOS(t.Context(), userID, familyID, "sos-key-1", dto.Point{Lat: &lat, Lng: &lng})
	if err != nil {
		t.Fatalf("StartSOS failed: %v", err)
	}
	if !repo.sawTxOnCreate || tx.calls != 1 || repo.createSOSCalls != 1 {
		t.Fatalf("expected tx execution, got sawTx=%v txCalls=%d createCalls=%d", repo.sawTxOnCreate, tx.calls, repo.createSOSCalls)
	}
	if ev1.CreatedAt.Location() != time.UTC {
		t.Fatalf("expected UTC CreatedAt, got %v", ev1.CreatedAt.Location())
	}
	if len(repo.outboxRows) != 1 {
		t.Fatalf("expected 1 outbox row, got %d", len(repo.outboxRows))
	}
	row := repo.outboxRows[0]
	if row.EventType != "sos_started" || row.FamilyID != familyID || row.ActorUserID != userID {
		t.Fatalf("unexpected outbox metadata: %+v", row)
	}

	var rawMap map[string]any
	if err := json.Unmarshal(row.Payload, &rawMap); err != nil {
		t.Fatal(err)
	}
	if len(rawMap) != 6 {
		t.Fatalf("expected exact 6 JSON keys, got %d: %v", len(rawMap), rawMap)
	}
	for _, key := range []string{"sos_id", "family_id", "family_name", "actor_user_id", "actor_name", "note"} {
		if _, ok := rawMap[key]; !ok {
			t.Fatalf("missing key %q in sos_started payload: %v", key, rawMap)
		}
	}
	if rawMap["sos_id"] != ev1.ID.String() || rawMap["family_name"] != "Keluarga Merapi" ||
		rawMap["actor_name"] != "Andi" || rawMap["note"] != "" {
		t.Fatalf("unexpected sos_started payload values: %v", rawMap)
	}

	// Same Idempotency-Key replay -> cached event, 0 new CreateSOS calls, 0 new outbox rows.
	evReplay, err := svc.StartSOS(t.Context(), userID, familyID, "sos-key-1", dto.Point{Lat: &lat, Lng: &lng})
	if err != nil {
		t.Fatalf("idempotency replay failed: %v", err)
	}
	if evReplay.ID != ev1.ID || repo.createSOSCalls != 1 || len(repo.outboxRows) != 1 {
		t.Fatalf("replay should not re-create or re-enqueue: calls=%d outbox=%d", repo.createSOSCalls, len(repo.outboxRows))
	}

	// New Idempotency-Key while SOS still active (CreateSOS returns isNew=false) -> 0 new outbox rows.
	evConflict, err := svc.StartSOS(t.Context(), userID, familyID, "sos-key-2", dto.Point{Lat: &lat, Lng: &lng})
	if err != nil {
		t.Fatalf("active SOS retry with new key failed: %v", err)
	}
	if evConflict.ID != ev1.ID || repo.createSOSCalls != 2 || len(repo.outboxRows) != 1 {
		t.Fatalf("active SOS conflict must not enqueue duplicate notification: calls=%d outbox=%d", repo.createSOSCalls, len(repo.outboxRows))
	}
}

func TestSafetyValidationAndCheckInResolveRegression(t *testing.T) {
	repo := newSafetyRepoMock()
	svc := service.NewSafetyServiceWithTransactor(repo, &spyTxRunner{})
	familyID, userID := uuid.New(), uuid.New()
	badLat := 95.0
	lng := 110.0

	if _, err := svc.StartSOS(t.Context(), userID, familyID, "k1", dto.Point{Lat: &badLat, Lng: &lng}); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected invalid coordinates error, got %v", err)
	}
	if _, err := svc.StartSOS(t.Context(), userID, familyID, "   ", dto.Point{}); err == nil || !errors.As(err, new(errx.Invalid)) {
		t.Fatalf("expected invalid idempotency key error, got %v", err)
	}

	checkin, err := svc.CheckIn(t.Context(), userID, familyID, "checkin-1", dto.CheckInRequest{Message: "Aman"})
	if err != nil || checkin.FamilyID != familyID || len(repo.outboxRows) != 0 {
		t.Fatalf("unexpected checkin result: %+v err=%v outbox=%d", checkin, err, len(repo.outboxRows))
	}

	resolved, err := svc.ResolveSOS(t.Context(), userID, uuid.New(), "resolve-1")
	if err != nil || resolved.ResolvedAt == nil {
		t.Fatalf("unexpected resolve result: %+v err=%v", resolved, err)
	}
}
