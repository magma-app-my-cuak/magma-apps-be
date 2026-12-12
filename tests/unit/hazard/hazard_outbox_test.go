package hazard_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/internal/app/hazard/service"
)

type txCtxKey struct{}

type spyHazardTx struct {
	calls int
}

func (s *spyHazardTx) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	s.calls++
	return fn(context.WithValue(ctx, txCtxKey{}, true))
}

type hazardOutboxRecord struct {
	EventType string
	Payload   dto.MagmaHazardOutboxPayload
	RawJSON   string
}

type hazardOutboxRepoMock struct {
	liveByFeed  map[string]entity.HazardSnapshot
	upserts     int
	outbox      []hazardOutboxRecord
	enqueueErr  error
	sawTxOnRead bool
}

func newHazardOutboxRepoMock() *hazardOutboxRepoMock {
	return &hazardOutboxRepoMock{liveByFeed: make(map[string]entity.HazardSnapshot)}
}

func (m *hazardOutboxRepoMock) ListHazardSnapshots(context.Context, bool) ([]entity.HazardSnapshot, error) {
	return nil, nil
}

func (m *hazardOutboxRepoMock) GetLiveHazardSnapshot(ctx context.Context, feed string) (entity.HazardSnapshot, bool, error) {
	m.sawTxOnRead, _ = ctx.Value(txCtxKey{}).(bool)
	snap, ok := m.liveByFeed[feed]
	return snap, ok, nil
}

func (m *hazardOutboxRepoMock) UpsertHazardSnapshot(_ context.Context, feed string, items []dto.Hazard, _ json.RawMessage, fetchedAt time.Time) error {
	encoded, err := json.Marshal(items)
	if err != nil {
		return err
	}
	m.upserts++
	m.liveByFeed[feed] = entity.HazardSnapshot{
		Feed:      feed,
		Mode:      "live",
		ItemsJSON: string(encoded),
		FetchedAt: fetchedAt,
	}
	return nil
}

func (m *hazardOutboxRepoMock) EnqueueHazardOutbox(_ context.Context, _ uuid.UUID, eventType string, payload []byte) error {
	if m.enqueueErr != nil {
		return m.enqueueErr
	}
	var parsed dto.MagmaHazardOutboxPayload
	if err := json.Unmarshal(payload, &parsed); err != nil {
		return err
	}
	m.outbox = append(m.outbox, hazardOutboxRecord{
		EventType: eventType,
		Payload:   parsed,
		RawJSON:   string(payload),
	})
	return nil
}

type stubHazardSource struct {
	items []dto.Hazard
	raw   json.RawMessage
	err   error
}

func (s *stubHazardSource) FetchHazardFeed(context.Context, string) ([]dto.Hazard, json.RawMessage, error) {
	return s.items, s.raw, s.err
}

func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }
func boolPtr(v bool) *bool        { return &v }

func TestSyncHazardFeedColdStartAndStaleNoOutbox(t *testing.T) {
	repo := newHazardOutboxRepoMock()
	tx := &spyHazardTx{}
	lat, lng := -7.54, 110.44
	src := &stubHazardSource{
		items: []dto.Hazard{{ID: "MER", Title: "Merapi", Lat: &lat, Lng: &lng, Level: intPtr(4)}},
		raw:   json.RawMessage(`[]`),
	}
	svc := service.NewHazardJobServiceWithTransactor(repo, src, tx)

	// Cold start: no live snapshot yet -> upsert baseline, 0 notifications.
	if err := svc.SyncHazardFeed(t.Context(), "volcanoes"); err != nil {
		t.Fatalf("cold start sync failed: %v", err)
	}
	if !repo.sawTxOnRead || tx.calls != 1 || repo.upserts != 1 || len(repo.outbox) != 0 {
		t.Fatalf("expected baseline upsert with 0 outbox rows, got tx=%d upserts=%d outbox=%d", tx.calls, repo.upserts, len(repo.outbox))
	}

	// Stale fetch (started < prev.FetchedAt): skip upsert and 0 notifications.
	snap := repo.liveByFeed["volcanoes"]
	snap.FetchedAt = time.Now().UTC().Add(time.Hour)
	repo.liveByFeed["volcanoes"] = snap
	src.items = []dto.Hazard{{ID: "SEMERU", Title: "Semeru", Lat: &lat, Lng: &lng, Level: intPtr(4)}}
	if err := svc.SyncHazardFeed(t.Context(), "volcanoes"); err != nil {
		t.Fatalf("stale sync failed: %v", err)
	}
	if repo.upserts != 1 || len(repo.outbox) != 0 {
		t.Fatalf("stale sync must not upsert or emit outbox, got upserts=%d outbox=%d", repo.upserts, len(repo.outbox))
	}
}

func TestSyncHazardFeedVolcanoDiffRules(t *testing.T) {
	repo := newHazardOutboxRepoMock()
	lat, lng := -7.54, 110.44
	prevItems, _ := json.Marshal([]dto.Hazard{
		{ID: "V1", Title: "Merapi", Lat: &lat, Lng: &lng, Level: intPtr(3)},
		{ID: "V2", Title: "Bromo", Lat: &lat, Lng: &lng, Level: intPtr(1)},
		{ID: "V3", Title: "Agung", Lat: &lat, Lng: &lng, Level: intPtr(3)},
	})
	repo.liveByFeed["volcanoes"] = entity.HazardSnapshot{
		Feed: "volcanoes", Mode: "live", ItemsJSON: string(prevItems), FetchedAt: time.Now().UTC().Add(-time.Minute),
	}

	src := &stubHazardSource{
		items: []dto.Hazard{
			{ID: "V1", Title: "Merapi", Lat: &lat, Lng: &lng, Level: intPtr(3)},   // unchanged -> 0
			{ID: "V2", Title: "Bromo", Lat: &lat, Lng: &lng, Level: intPtr(2)},    // 1 -> 2 -> waspada
			{ID: "V3", Title: "Agung", Lat: &lat, Lng: &lng, Level: intPtr(2)},    // de-escalation 3 -> 2 -> 0
			{ID: "V4", Title: "Sinabung", Lat: &lat, Lng: &lng, Level: intPtr(4)}, // new level 4 -> awas
			{ID: "V5", Title: "Normal", Lat: &lat, Lng: &lng, Level: intPtr(1)},   // new level 1 -> 0
		},
		raw: json.RawMessage(`[]`),
	}
	svc := service.NewHazardJobServiceWithTransactor(repo, src, &spyHazardTx{})
	if err := svc.SyncHazardFeed(t.Context(), "volcanoes"); err != nil {
		t.Fatalf("volcano sync failed: %v", err)
	}
	if len(repo.outbox) != 2 {
		t.Fatalf("expected 2 volcano alerts (V2, V4), got %d: %+v", len(repo.outbox), repo.outbox)
	}
	if repo.outbox[0].EventType != "magma_hazard" || repo.outbox[0].Payload.HazardType != "volcano" ||
		repo.outbox[0].Payload.SourceID != "V2" || repo.outbox[0].Payload.Severity != "waspada" {
		t.Fatalf("unexpected first volcano alert: %+v", repo.outbox[0])
	}
	if repo.outbox[1].Payload.SourceID != "V4" || repo.outbox[1].Payload.Severity != "awas" {
		t.Fatalf("unexpected second volcano alert: %+v", repo.outbox[1])
	}
}

func TestSyncHazardFeedEarthquakeAndGroundMovementDiffRules(t *testing.T) {
	repo := newHazardOutboxRepoMock()
	lat, lng := -8.2, 115.1
	eqPrev, _ := json.Marshal([]dto.Hazard{
		{ID: "EQ1", Title: "Gempa Bali", Lat: &lat, Lng: &lng, Magnitude: floatPtr(5.2), Tsunami: boolPtr(false)},
	})
	repo.liveByFeed["earthquakes"] = entity.HazardSnapshot{
		Feed: "earthquakes", Mode: "live", ItemsJSON: string(eqPrev), FetchedAt: time.Now().UTC().Add(-time.Minute),
	}

	// Same ID unchanged -> 0 outbox rows.
	src := &stubHazardSource{
		items: []dto.Hazard{{ID: "EQ1", Title: "Gempa Bali", Lat: &lat, Lng: &lng, Magnitude: floatPtr(5.2), Tsunami: boolPtr(false)}},
		raw:   json.RawMessage(`{}`),
	}
	svc := service.NewHazardJobServiceWithTransactor(repo, src, &spyHazardTx{})
	if err := svc.SyncHazardFeed(t.Context(), "earthquakes"); err != nil {
		t.Fatal(err)
	}
	if len(repo.outbox) != 0 {
		t.Fatalf("unchanged earthquake should emit 0 alerts, got %d", len(repo.outbox))
	}

	// Same ID escalated tsunami false -> true -> 1 alert.
	src.items = []dto.Hazard{{ID: "EQ1", Title: "Gempa Bali", Lat: &lat, Lng: &lng, Magnitude: floatPtr(5.2), Tsunami: boolPtr(true)}}
	if err := svc.SyncHazardFeed(t.Context(), "earthquakes"); err != nil {
		t.Fatal(err)
	}
	if len(repo.outbox) != 1 || repo.outbox[0].Payload.Severity != "tsunami_warning" {
		t.Fatalf("expected tsunami_warning alert, got %+v", repo.outbox)
	}

	// New earthquake ID -> 1 alert.
	src.items = []dto.Hazard{{ID: "EQ2", Title: "Gempa Maluku", Lat: &lat, Lng: &lng, Magnitude: floatPtr(6.4), Tsunami: boolPtr(false)}}
	if err := svc.SyncHazardFeed(t.Context(), "earthquakes"); err != nil {
		t.Fatal(err)
	}
	if len(repo.outbox) != 2 || repo.outbox[1].Payload.SourceID != "EQ2" || repo.outbox[1].Payload.Severity != "high" {
		t.Fatalf("expected EQ2 high alert, got %+v", repo.outbox)
	}

	// Ground movements: new ID with nil coords preserves null lat/lng; repeat emits 0.
	gmPrev, _ := json.Marshal([]dto.Hazard{{ID: "GM1", Title: "Gerakan Tanah Lama"}})
	repo.liveByFeed["ground-movements"] = entity.HazardSnapshot{
		Feed: "ground-movements", Mode: "live", ItemsJSON: string(gmPrev), FetchedAt: time.Now().UTC().Add(-time.Minute),
	}
	src.items = []dto.Hazard{
		{ID: "GM1", Title: "Gerakan Tanah Lama"},
		{ID: "GM2", Title: "Gerakan Tanah Baru", Lat: nil, Lng: nil},
	}
	if err := svc.SyncHazardFeed(t.Context(), "ground-movements"); err != nil {
		t.Fatal(err)
	}
	if len(repo.outbox) != 3 {
		t.Fatalf("expected 1 new ground-movement alert, got %+v", repo.outbox)
	}
	gmRecord := repo.outbox[2]
	if gmRecord.Payload.HazardType != "ground_movement" || gmRecord.Payload.SourceID != "GM2" ||
		gmRecord.Payload.Lat != nil || gmRecord.Payload.Lng != nil {
		t.Fatalf("unexpected ground movement payload: %+v", gmRecord.Payload)
	}

	// Enqueue failure propagates error.
	repo.enqueueErr = errors.New("outbox insert error")
	src.items = []dto.Hazard{{ID: "GM3", Title: "Gerakan Tanah 3"}}
	if err := svc.SyncHazardFeed(t.Context(), "ground-movements"); err == nil {
		t.Fatal("expected outbox error propagation")
	}
}
