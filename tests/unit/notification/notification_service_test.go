package notification_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/notification/service"
	"github.com/magma-apps/magma-apps-be/pkg/firebase"
)

type notifRepoMock struct {
	claimedEvents   []entity.NotificationOutboxEvent
	claimEventsErr  error
	publishedIDs    []uuid.UUID
	deliveryEvents  map[uuid.UUID]entity.NotificationOutboxEvent
	completedEvents map[uuid.UUID]bool
	failures        map[uuid.UUID]struct {
		err   string
		lease time.Time
	}
	familyTargets []entity.UserDeviceTarget
	hazardTargets []entity.UserDeviceTarget
	deletedIDs    []uuid.UUID

	lastFamilyQuery struct {
		familyID      uuid.UUID
		excludeUserID uuid.UUID
		targetUserID  *uuid.UUID
	}
	lastHazardQuery struct {
		lat, lng     *float64
		radiusMeters float64
		broadcastAll bool
	}
}

func newNotifRepoMock() *notifRepoMock {
	return &notifRepoMock{
		deliveryEvents:  make(map[uuid.UUID]entity.NotificationOutboxEvent),
		completedEvents: make(map[uuid.UUID]bool),
		failures: make(map[uuid.UUID]struct {
			err   string
			lease time.Time
		}),
	}
}

func (m *notifRepoMock) ClaimOutboxEvents(context.Context, int, time.Duration) ([]entity.NotificationOutboxEvent, error) {
	return m.claimedEvents, m.claimEventsErr
}

func (m *notifRepoMock) MarkOutboxPublished(_ context.Context, id uuid.UUID) error {
	m.publishedIDs = append(m.publishedIDs, id)
	return nil
}

func (m *notifRepoMock) ClaimOutboxForDelivery(_ context.Context, id uuid.UUID, _ time.Duration) (entity.NotificationOutboxEvent, error) {
	if m.completedEvents[id] {
		return entity.NotificationOutboxEvent{}, nil
	}
	ev, ok := m.deliveryEvents[id]
	if !ok {
		return entity.NotificationOutboxEvent{}, errx.NotFound
	}
	return ev, nil
}

func (m *notifRepoMock) MarkOutboxCompleted(_ context.Context, id uuid.UUID) error {
	m.completedEvents[id] = true
	return nil
}

func (m *notifRepoMock) RecordOutboxFailure(_ context.Context, id uuid.UUID, lastError string, nextLease time.Time) error {
	m.failures[id] = struct {
		err   string
		lease time.Time
	}{err: lastError, lease: nextLease}
	return nil
}

func (m *notifRepoMock) ListFamilyDeviceTargets(_ context.Context, familyID, excludeUserID uuid.UUID, targetUserID *uuid.UUID) ([]entity.UserDeviceTarget, error) {
	m.lastFamilyQuery = struct {
		familyID      uuid.UUID
		excludeUserID uuid.UUID
		targetUserID  *uuid.UUID
	}{familyID: familyID, excludeUserID: excludeUserID, targetUserID: targetUserID}
	return m.familyTargets, nil
}

func (m *notifRepoMock) ListHazardDeviceTargets(_ context.Context, lat, lng *float64, radiusMeters float64, broadcastAll bool) ([]entity.UserDeviceTarget, error) {
	m.lastHazardQuery = struct {
		lat, lng     *float64
		radiusMeters float64
		broadcastAll bool
	}{lat: lat, lng: lng, radiusMeters: radiusMeters, broadcastAll: broadcastAll}
	return m.hazardTargets, nil
}

func (m *notifRepoMock) DeleteUserDeviceByID(_ context.Context, id uuid.UUID) error {
	m.deletedIDs = append(m.deletedIDs, id)
	return nil
}

type notifQueueMock struct {
	err  error
	jobs []dto.SendNotificationJob
}

func (q *notifQueueMock) EnqueueSendNotification(_ context.Context, _ uuid.UUID, job dto.SendNotificationJob) error {
	q.jobs = append(q.jobs, job)
	return q.err
}

type fcmSenderMock struct {
	enabled bool
	sent    []dto.PushMessage
	errByTk map[string]error
}

func (f *fcmSenderMock) Enabled() bool {
	return f.enabled
}

func (f *fcmSenderMock) Send(_ context.Context, msg dto.PushMessage) error {
	f.sent = append(f.sent, msg)
	if f.errByTk != nil {
		if err, ok := f.errByTk[msg.Token]; ok {
			return err
		}
	}
	return nil
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Logger
	log.Logger = zerolog.New(&buf)
	t.Cleanup(func() { log.Logger = prev })
	return &buf
}

func TestPublishOutboxFailureAndRecovery(t *testing.T) {
	repo := newNotifRepoMock()
	outboxID := uuid.New()
	repo.claimedEvents = []entity.NotificationOutboxEvent{{ID: outboxID, EventType: "sos_started"}}
	q := &notifQueueMock{err: errors.New("redis unavailable")}
	svc := service.NewNotificationJobService(repo, q, &fcmSenderMock{enabled: false})

	if err := svc.PublishOutbox(t.Context()); err == nil {
		t.Fatal("expected enqueue failure error")
	}
	if len(repo.publishedIDs) != 0 {
		t.Fatalf("failed enqueue must not mark published, got %v", repo.publishedIDs)
	}
	if failRec, ok := repo.failures[outboxID]; !ok || !strings.Contains(failRec.err, "redis unavailable") {
		t.Fatalf("expected failure record, got %+v", repo.failures)
	}

	q.err = nil
	if err := svc.PublishOutbox(t.Context()); err != nil {
		t.Fatalf("recovery publish failed: %v", err)
	}
	if len(repo.publishedIDs) != 1 || repo.publishedIDs[0] != outboxID || len(q.jobs) != 2 {
		t.Fatalf("expected 1 published ID and 2 enqueue attempts, got pub=%v jobs=%d", repo.publishedIDs, len(q.jobs))
	}
}

func TestProcessOutboxDevNoOpAndIdempotency(t *testing.T) {
	repo := newNotifRepoMock()
	outboxID := uuid.New()
	missingID := uuid.New()
	repo.deliveryEvents[outboxID] = entity.NotificationOutboxEvent{
		ID:          outboxID,
		EventType:   "sos_started",
		PayloadJSON: `{}`,
	}
	fcm := &fcmSenderMock{enabled: false}
	svc := service.NewNotificationJobService(repo, &notifQueueMock{}, fcm)

	if err := svc.ProcessOutboxEvent(t.Context(), outboxID); err != nil {
		t.Fatalf("dev no-op failed: %v", err)
	}
	if !repo.completedEvents[outboxID] || len(fcm.sent) != 0 {
		t.Fatalf("expected completed with 0 sends, completed=%v sent=%d", repo.completedEvents[outboxID], len(fcm.sent))
	}

	// Already completed -> idempotent nil.
	if err := svc.ProcessOutboxEvent(t.Context(), outboxID); err != nil {
		t.Fatalf("expected idempotent nil, got %v", err)
	}

	// Missing outbox row -> errx.NotFound.
	if err := svc.ProcessOutboxEvent(t.Context(), missingID); !errors.Is(err, errx.NotFound) {
		t.Fatalf("expected errx.NotFound, got %v", err)
	}
}

func TestProcessOutboxFanOutAndUUPDPLogSafety(t *testing.T) {
	logBuf := captureLogs(t)
	repo := newNotifRepoMock()
	fcm := &fcmSenderMock{enabled: true}
	svc := service.NewNotificationJobService(repo, &notifQueueMock{}, fcm)

	familyID, actorID, targetID := uuid.New(), uuid.New(), uuid.New()
	sosID, pingID := uuid.New(), uuid.New()
	secretToken1 := "fcm-token-secret-device-1"
	secretToken2 := "fcm-token-secret-device-2"
	secretPingMsg := "Tolong jemput di depan gang 7"
	secretNote := "Kontak +6281234567890"

	// 1) sos_started
	sosOutboxID := uuid.New()
	sosPayload, _ := json.Marshal(dto.SOSStartedOutboxPayload{
		SOSID: sosID, FamilyID: familyID, FamilyName: "Keluarga Merapi",
		ActorUserID: actorID, ActorName: "Andi", Note: secretNote,
	})
	repo.deliveryEvents[sosOutboxID] = entity.NotificationOutboxEvent{
		ID: sosOutboxID, EventType: "sos_started", FamilyID: &familyID, ActorUserID: &actorID, PayloadJSON: string(sosPayload),
	}
	repo.familyTargets = []entity.UserDeviceTarget{
		{ID: uuid.New(), UserID: targetID, FCMToken: secretToken1, Platform: "android"},
	}

	if err := svc.ProcessOutboxEvent(t.Context(), sosOutboxID); err != nil {
		t.Fatalf("sos_started failed: %v", err)
	}
	if repo.lastFamilyQuery.familyID != familyID || repo.lastFamilyQuery.excludeUserID != actorID || repo.lastFamilyQuery.targetUserID != nil {
		t.Fatalf("unexpected sos target query: %+v", repo.lastFamilyQuery)
	}
	if len(fcm.sent) != 1 || fcm.sent[0].ChannelID != "cuak_family_sos" || fcm.sent[0].Data["event_type"] != "sos_started" ||
		fcm.sent[0].Data["sos_id"] != sosID.String() {
		t.Fatalf("unexpected sos push message: %+v", fcm.sent)
	}

	// 2) family_ping targeted
	pingOutboxID := uuid.New()
	pingPayload, _ := json.Marshal(dto.FamilyPingOutboxPayload{
		PingID: pingID, FamilyID: familyID, FamilyName: "Keluarga Merapi",
		ActorUserID: actorID, ActorName: "Andi", TargetUserID: &targetID, Message: secretPingMsg,
	})
	repo.deliveryEvents[pingOutboxID] = entity.NotificationOutboxEvent{
		ID: pingOutboxID, EventType: "family_ping", FamilyID: &familyID, ActorUserID: &actorID, PayloadJSON: string(pingPayload),
	}
	if err := svc.ProcessOutboxEvent(t.Context(), pingOutboxID); err != nil {
		t.Fatalf("family_ping failed: %v", err)
	}
	if repo.lastFamilyQuery.targetUserID == nil || *repo.lastFamilyQuery.targetUserID != targetID {
		t.Fatalf("expected targetUserID filter, got %+v", repo.lastFamilyQuery.targetUserID)
	}
	if fcm.sent[1].ChannelID != "cuak_general_info" || fcm.sent[1].Data["event_type"] != "family_ping" || fcm.sent[1].Body != secretPingMsg {
		t.Fatalf("unexpected ping push message: %+v", fcm.sent[1])
	}

	// 3) magma_hazard with nil lat/lng -> broadcastAll=true and lat/lng omitted from FCM data
	gmOutboxID := uuid.New()
	gmPayload, _ := json.Marshal(dto.MagmaHazardOutboxPayload{
		HazardType: "ground_movement", SourceID: "GM-99", Title: "Gerakan Tanah Sleman", Severity: "advisory",
	})
	repo.deliveryEvents[gmOutboxID] = entity.NotificationOutboxEvent{
		ID: gmOutboxID, EventType: "magma_hazard", PayloadJSON: string(gmPayload),
	}
	repo.hazardTargets = []entity.UserDeviceTarget{
		{ID: uuid.New(), UserID: targetID, FCMToken: secretToken2, Platform: "android"},
	}
	if err := svc.ProcessOutboxEvent(t.Context(), gmOutboxID); err != nil {
		t.Fatalf("magma_hazard nil coords failed: %v", err)
	}
	if !repo.lastHazardQuery.broadcastAll {
		t.Fatal("expected broadcastAll=true when lat/lng are nil")
	}
	if _, hasLat := fcm.sent[2].Data["lat"]; hasLat {
		t.Fatalf("expected lat omitted when nil, got %+v", fcm.sent[2].Data)
	}
	if _, hasLng := fcm.sent[2].Data["lng"]; hasLng {
		t.Fatalf("expected lng omitted when nil, got %+v", fcm.sent[2].Data)
	}
	if fcm.sent[2].ChannelID != "cuak_hazard_alert" || fcm.sent[2].Data["source_id"] != "GM-99" {
		t.Fatalf("unexpected hazard push message: %+v", fcm.sent[2])
	}

	// 4) magma_hazard tsunami_warning with coords -> broadcastAll=true and lat/lng included
	tsunamiOutboxID := uuid.New()
	lat, lng := -8.5, 115.2
	tsPayload, _ := json.Marshal(dto.MagmaHazardOutboxPayload{
		HazardType: "earthquake", SourceID: "EQ-10", Title: "Gempa Selatan Bali", Severity: "tsunami_warning", Lat: &lat, Lng: &lng,
	})
	repo.deliveryEvents[tsunamiOutboxID] = entity.NotificationOutboxEvent{
		ID: tsunamiOutboxID, EventType: "magma_hazard", PayloadJSON: string(tsPayload),
	}
	if err := svc.ProcessOutboxEvent(t.Context(), tsunamiOutboxID); err != nil {
		t.Fatalf("magma_hazard tsunami failed: %v", err)
	}
	if !repo.lastHazardQuery.broadcastAll || fcm.sent[3].Data["lat"] != "-8.5" || fcm.sent[3].Data["lng"] != "115.2" {
		t.Fatalf("unexpected tsunami hazard dispatch: query=%+v data=%+v", repo.lastHazardQuery, fcm.sent[3].Data)
	}

	// Verify UU PDP: zero tokens, phone numbers, raw ping message, or note leaked in logs.
	logs := logBuf.String()
	for _, forbidden := range []string{secretToken1, secretToken2, secretPingMsg, secretNote, "+6281234567890"} {
		if strings.Contains(logs, forbidden) {
			t.Fatalf("UU PDP violation: log leaked %q in %s", forbidden, logs)
		}
	}
}

func TestProcessOutboxErrorHandlingAndUnregisteredCleanup(t *testing.T) {
	repo := newNotifRepoMock()
	familyID, actorID := uuid.New(), uuid.New()
	staleDevID, permanentDevID, transientDevID := uuid.New(), uuid.New(), uuid.New()

	// Unregistered + permanent failure -> stale device deleted, permanent NOT deleted, outbox completed.
	outbox1 := uuid.New()
	payload, _ := json.Marshal(dto.SOSStartedOutboxPayload{
		SOSID: uuid.New(), FamilyID: familyID, FamilyName: "F1", ActorUserID: actorID, ActorName: "A1",
	})
	repo.deliveryEvents[outbox1] = entity.NotificationOutboxEvent{
		ID: outbox1, EventType: "sos_started", FamilyID: &familyID, ActorUserID: &actorID, PayloadJSON: string(payload),
	}
	repo.familyTargets = []entity.UserDeviceTarget{
		{ID: staleDevID, UserID: uuid.New(), FCMToken: "stale-tok", Platform: "android"},
		{ID: permanentDevID, UserID: uuid.New(), FCMToken: "bad-tok", Platform: "android"},
	}
	fcm := &fcmSenderMock{
		enabled: true,
		errByTk: map[string]error{
			"stale-tok": &firebase.FCMError{StatusCode: http.StatusNotFound, Status: "NOT_FOUND", ErrorCode: "UNREGISTERED", Unregistered: true},
			"bad-tok":   &firebase.FCMError{StatusCode: http.StatusBadRequest, Status: "INVALID_ARGUMENT", Retryable: false},
		},
	}
	svc := service.NewNotificationJobService(repo, &notifQueueMock{}, fcm)
	if err := svc.ProcessOutboxEvent(t.Context(), outbox1); err != nil {
		t.Fatalf("expected unregistered + permanent error to complete outbox, got %v", err)
	}
	if len(repo.deletedIDs) != 1 || repo.deletedIDs[0] != staleDevID || !repo.completedEvents[outbox1] {
		t.Fatalf("expected only stale device deleted and outbox completed: deleted=%v completed=%v", repo.deletedIDs, repo.completedEvents[outbox1])
	}

	// Retryable error -> sets backoff lease_until + sanitized last_error and returns error.
	outbox2 := uuid.New()
	repo.deliveryEvents[outbox2] = entity.NotificationOutboxEvent{
		ID: outbox2, EventType: "sos_started", FamilyID: &familyID, ActorUserID: &actorID, PayloadJSON: string(payload),
	}
	repo.familyTargets = []entity.UserDeviceTarget{
		{ID: transientDevID, UserID: uuid.New(), FCMToken: "secret-transient-tok", Platform: "android"},
	}
	fcm.errByTk["secret-transient-tok"] = &firebase.FCMError{
		StatusCode: http.StatusServiceUnavailable, Status: "UNAVAILABLE", Retryable: true,
	}
	before := time.Now().UTC()
	err := svc.ProcessOutboxEvent(t.Context(), outbox2)
	if err == nil {
		t.Fatal("expected retryable error to return non-nil error")
	}
	if repo.completedEvents[outbox2] {
		t.Fatal("retryable failure must not mark outbox completed")
	}
	failRec, ok := repo.failures[outbox2]
	if !ok || failRec.lease.Before(before.Add(25*time.Second)) || len(failRec.err) > 300 {
		t.Fatalf("unexpected failure record: %+v", failRec)
	}
	if strings.Contains(failRec.err, "secret-transient-tok") {
		t.Fatalf("last_error leaked FCM token: %q", failRec.err)
	}
}

type retryableUTF8Error struct {
	msg string
}

func (e retryableUTF8Error) Error() string     { return e.msg }
func (e retryableUTF8Error) IsRetryable() bool { return true }

func TestOutboxFailureTruncatesUTF8OnRuneBoundary(t *testing.T) {
	// 298 ASCII bytes + 4-byte UTF-8 rune ("🌊" at bytes 298..301, crossing byte 300) + trailing ASCII.
	errMsg := strings.Repeat("a", 298) + "🌊" + strings.Repeat("b", 20)

	// 1) PublishOutbox failure error truncation
	repo := newNotifRepoMock()
	pubOutboxID := uuid.New()
	repo.claimedEvents = []entity.NotificationOutboxEvent{{ID: pubOutboxID, EventType: "sos_started"}}
	q := &notifQueueMock{err: errors.New(errMsg)}
	svc := service.NewNotificationJobService(repo, q, &fcmSenderMock{enabled: false})

	if err := svc.PublishOutbox(t.Context()); err == nil {
		t.Fatal("expected PublishOutbox error")
	}
	pubFail, ok := repo.failures[pubOutboxID]
	if !ok {
		t.Fatalf("expected failure record for %s", pubOutboxID)
	}
	if !utf8.ValidString(pubFail.err) {
		t.Fatalf("PublishOutbox recorded invalid UTF-8 lastError: %q", pubFail.err)
	}
	if gotRunes := utf8.RuneCountInString(pubFail.err); gotRunes > 300 {
		t.Fatalf("PublishOutbox lastError exceeded 300 runes: got %d", gotRunes)
	}
	if !strings.HasPrefix(pubFail.err, strings.Repeat("a", 298)+"🌊") {
		t.Fatalf("PublishOutbox truncated before expected 4-byte rune boundary: %q", pubFail.err)
	}

	// 2) ProcessOutboxEvent retryable failure error truncation
	procOutboxID := uuid.New()
	familyID, actorID := uuid.New(), uuid.New()
	sosPayload, _ := json.Marshal(dto.SOSStartedOutboxPayload{
		SOSID: uuid.New(), FamilyID: familyID, FamilyName: "F1", ActorUserID: actorID, ActorName: "A1",
	})
	repo.deliveryEvents[procOutboxID] = entity.NotificationOutboxEvent{
		ID: procOutboxID, EventType: "sos_started", FamilyID: &familyID, ActorUserID: &actorID, PayloadJSON: string(sosPayload),
	}
	repo.familyTargets = []entity.UserDeviceTarget{
		{ID: uuid.New(), UserID: uuid.New(), FCMToken: "tok-utf8", Platform: "android"},
	}
	fcm := &fcmSenderMock{
		enabled: true,
		errByTk: map[string]error{"tok-utf8": retryableUTF8Error{msg: errMsg}},
	}
	svc = service.NewNotificationJobService(repo, &notifQueueMock{}, fcm)

	if err := svc.ProcessOutboxEvent(t.Context(), procOutboxID); err == nil {
		t.Fatal("expected ProcessOutboxEvent retryable error")
	}
	procFail, ok := repo.failures[procOutboxID]
	if !ok {
		t.Fatalf("expected failure record for %s", procOutboxID)
	}
	if !utf8.ValidString(procFail.err) {
		t.Fatalf("ProcessOutboxEvent recorded invalid UTF-8 lastError: %q", procFail.err)
	}
	if gotRunes := utf8.RuneCountInString(procFail.err); gotRunes > 300 {
		t.Fatalf("ProcessOutboxEvent lastError exceeded 300 runes: got %d", gotRunes)
	}
}

func TestProcessOutboxMagmaHazardTsunamiCaseInsensitive(t *testing.T) {
	for _, severity := range []string{"  TSUNAMI_WARNING  ", "  TsUnAmI  "} {
		t.Run(strings.TrimSpace(severity), func(t *testing.T) {
			repo := newNotifRepoMock()
			fcm := &fcmSenderMock{enabled: true}
			svc := service.NewNotificationJobService(repo, &notifQueueMock{}, fcm)

			outboxID := uuid.New()
			lat, lng := -8.5, 115.2
			payload, _ := json.Marshal(dto.MagmaHazardOutboxPayload{
				HazardType: "earthquake",
				SourceID:   "EQ-TSU-CASE",
				Title:      "Gempa Selatan Bali",
				Severity:   severity,
				Lat:        &lat,
				Lng:        &lng,
			})
			repo.deliveryEvents[outboxID] = entity.NotificationOutboxEvent{
				ID:          outboxID,
				EventType:   "magma_hazard",
				PayloadJSON: string(payload),
			}
			repo.hazardTargets = []entity.UserDeviceTarget{
				{ID: uuid.New(), UserID: uuid.New(), FCMToken: "tok-tsu", Platform: "android"},
			}

			if err := svc.ProcessOutboxEvent(t.Context(), outboxID); err != nil {
				t.Fatalf("ProcessOutboxEvent failed: %v", err)
			}
			if !repo.lastHazardQuery.broadcastAll {
				t.Fatalf("expected broadcastAll=true for severity %q with non-nil coords", severity)
			}
			if repo.lastHazardQuery.radiusMeters != 250_000.0 {
				t.Fatalf("expected extended radius 250000 for severity %q, got %v", severity, repo.lastHazardQuery.radiusMeters)
			}
			if len(fcm.sent) != 1 || fcm.sent[0].Title != "Peringatan Gempa & Potensi Tsunami" {
				t.Fatalf("unexpected tsunami push message: %+v", fcm.sent)
			}
		})
	}
}
