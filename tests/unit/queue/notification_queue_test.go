package queue_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/queue"
	"github.com/magma-apps/magma-apps-be/internal/scheduler"
)

type stubNotifJobService struct {
	publishCalls   chan struct{}
	processedIDs   chan uuid.UUID
	processErrByID map[uuid.UUID]error
}

func (s *stubNotifJobService) PublishOutbox(context.Context) error {
	if s.publishCalls != nil {
		select {
		case s.publishCalls <- struct{}{}:
		default:
		}
	}
	return nil
}

func (s *stubNotifJobService) ProcessOutboxEvent(_ context.Context, id uuid.UUID) error {
	if s.processedIDs != nil {
		s.processedIDs <- id
	}
	if err, ok := s.processErrByID[id]; ok {
		return err
	}
	return nil
}

type noopDBPinger struct{}

func (noopDBPinger) PingContext(context.Context) error { return nil }

type noopLocJobService struct{}

func (noopLocJobService) CleanLocationHistory(context.Context) error { return nil }

func TestNotificationQueueEnqueueHandlerAndScheduler(t *testing.T) {
	redisServer := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: redisServer.Addr(), DB: 1})
	t.Cleanup(func() { _ = client.Close() })

	outboxID := uuid.New()
	jobSvc := &stubNotifJobService{
		publishCalls:   make(chan struct{}, 2),
		processedIDs:   make(chan uuid.UUID, 2),
		processErrByID: make(map[uuid.UUID]error),
	}

	// Verify scheduler registers scheduled:publish_notifications.
	jobs := scheduler.NewJobs(noopDBPinger{}, client, noopLocJobService{}, nil, nil, jobSvc)
	foundNotifSchedule := false
	for i := range jobs {
		if jobs[i].Type == queue.TypeScheduledPublishNotifications {
			foundNotifSchedule = true
			if jobs[i].Spec != "@every 5s" {
				t.Fatalf("unexpected notification schedule spec: %q", jobs[i].Spec)
			}
			jobs[i].Spec = "@every 1s"
		}
	}
	if !foundNotifSchedule {
		t.Fatal("scheduler.NewJobs did not register TypeScheduledPublishNotifications")
	}

	worker, err := queue.NewWorker(client, 1, jobs, prometheus.NewRegistry(), queue.NotificationHandler(jobSvc))
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(worker.Shutdown)

	notifQ := queue.NewNotificationQueue(client)
	if err := notifQ.EnqueueSendNotification(t.Context(), outboxID, dto.SendNotificationJob{OutboxID: outboxID}); err != nil {
		t.Fatalf("first enqueue failed: %v", err)
	}
	// Duplicate within Unique(50s) window must return nil idempotently.
	if err := notifQ.EnqueueSendNotification(t.Context(), outboxID, dto.SendNotificationJob{OutboxID: outboxID}); err != nil {
		t.Fatalf("duplicate enqueue should return nil, got %v", err)
	}

	select {
	case got := <-jobSvc.processedIDs:
		if got != outboxID {
			t.Fatalf("processed outboxID = %s, want %s", got, outboxID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for notification:send_fcm task")
	}

	select {
	case <-jobSvc.publishCalls:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for scheduled:publish_notifications tick")
	}
}

func TestNotificationHandlerSkipRetryOnInvalidOrMissing(t *testing.T) {
	missingID := uuid.New()
	invalidID := uuid.New()
	jobSvc := &stubNotifJobService{
		processErrByID: map[uuid.UUID]error{
			missingID: errx.NotFound,
			invalidID: errx.Invalid("malformed payload"),
		},
	}
	handler := queue.NotificationHandler(jobSvc)
	if handler.Type != queue.TypeNotificationSendFCM {
		t.Fatalf("unexpected handler type %q", handler.Type)
	}

	for _, tc := range []struct {
		name    string
		payload []byte
	}{
		{"malformed json", []byte(`{bad`)},
		{"nil uuid", []byte(`{"outbox_id":"00000000-0000-0000-0000-000000000000"}`)},
		{"not found", func() []byte { b, _ := json.Marshal(dto.SendNotificationJob{OutboxID: missingID}); return b }()},
		{"invalid outbox", func() []byte { b, _ := json.Marshal(dto.SendNotificationJob{OutboxID: invalidID}); return b }()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := handler.Handler(context.Background(), asynq.NewTask(queue.TypeNotificationSendFCM, tc.payload))
			if !errors.Is(err, asynq.SkipRetry) {
				t.Fatalf("expected asynq.SkipRetry, got %v", err)
			}
		})
	}
}
