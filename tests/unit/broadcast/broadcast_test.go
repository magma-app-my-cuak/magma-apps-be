package broadcast_test

import (
	"context"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/internal/queue"
	"github.com/magma-apps/magma-apps-be/pkg/sms"
)

func TestEnqueueUsesOneTaskPerOutboxEvent(t *testing.T) {
	redisServer := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: redisServer.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	producer := queue.NewBroadcastQueue(redisClient)
	eventID := uuid.New()
	job := dto.SendBroadcastJob{BatchID: uuid.New()}
	for range 2 {
		if err := producer.EnqueueSendBatch(context.Background(), eventID, job); err != nil {
			t.Fatal(err)
		}
	}
	inspector := asynq.NewInspectorFromRedisClient(redisClient)
	tasks, err := inspector.ListPendingTasks("default")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID != eventID.String() || tasks[0].Type != queue.TypeBroadcastSendBatch {
		t.Fatalf("expected one broadcast task with the outbox ID, got %v", tasks)
	}
}

func TestEstimateSegmentsWithSimulationPrefix(t *testing.T) {
	for _, test := range []struct {
		name, message, encoding string
		segments                int
	}{
		{"basic", "[SIMULASI CUAK] Saya aman", "GSM-7", 1},
		{"extension", "[SIMULASI CUAK] " + strings.Repeat("^", 73), "GSM-7", 2},
		{"unicode", "[SIMULASI CUAK] " + strings.Repeat("\U0001f6a9", 28), "UCS-2", 2},
		{"gsm non ASCII", "\u00a7\u20ac", "GSM-7", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			encoding, segments := sms.EstimateSegments(test.message)
			if encoding != test.encoding || segments != test.segments {
				t.Fatalf("got %s/%d, want %s/%d", encoding, segments, test.encoding, test.segments)
			}
		})
	}
}
