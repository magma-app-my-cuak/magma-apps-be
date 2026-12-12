package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

type notificationQueue struct {
	client *asynq.Client
}

var _ contracts.NotificationQueue = (*notificationQueue)(nil)

func NewNotificationQueue(client redis.UniversalClient) contracts.NotificationQueue {
	return &notificationQueue{client: asynq.NewClientFromRedisClient(client)}
}

func (q *notificationQueue) EnqueueSendNotification(ctx context.Context, _ uuid.UUID, job dto.SendNotificationJob) error {
	payload, err := json.Marshal(job)
	if err != nil {
		return err
	}
	_, err = q.client.EnqueueContext(
		ctx,
		asynq.NewTask(TypeNotificationSendFCM, payload),
		asynq.Queue(defaultQueue),
		asynq.Timeout(60*time.Second),
		asynq.MaxRetry(3),
		asynq.Unique(50*time.Second),
		asynq.Retention(time.Minute),
	)
	if errors.Is(err, asynq.ErrDuplicateTask) {
		return nil
	}
	return err
}

func NotificationHandler(jobService contracts.NotificationJobService) TaskHandler {
	return TaskHandler{
		Type: TypeNotificationSendFCM,
		Handler: func(ctx context.Context, task *asynq.Task) error {
			var job dto.SendNotificationJob
			if err := json.Unmarshal(task.Payload(), &job); err != nil || job.OutboxID == uuid.Nil {
				return fmt.Errorf("invalid notification job payload: %w", asynq.SkipRetry)
			}
			err := jobService.ProcessOutboxEvent(ctx, job.OutboxID)
			if errors.Is(err, errx.NotFound) {
				return fmt.Errorf("notification outbox missing: %w", asynq.SkipRetry)
			}
			var invErr errx.Invalid
			if errors.As(err, &invErr) {
				return fmt.Errorf("notification outbox invalid: %w", asynq.SkipRetry)
			}
			return err
		},
	}
}
