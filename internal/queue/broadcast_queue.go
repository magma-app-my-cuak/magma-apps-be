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

const defaultQueue = "default"

type broadcastQueue struct {
	client    *asynq.Client
	inspector *asynq.Inspector
}

func NewBroadcastQueue(client redis.UniversalClient) contracts.BroadcastQueue {
	return &broadcastQueue{client: asynq.NewClientFromRedisClient(client), inspector: asynq.NewInspectorFromRedisClient(client)}
}

func (q *broadcastQueue) EnqueueSendBatch(ctx context.Context, eventID uuid.UUID, job dto.SendBroadcastJob) error {
	payload, err := json.Marshal(job)
	if err != nil {
		return err
	}
	taskID := eventID.String()
	_, err = q.client.EnqueueContext(ctx, asynq.NewTask(TypeBroadcastSendBatch, payload),
		asynq.TaskID(taskID), asynq.Queue(defaultQueue), asynq.Timeout(2*time.Minute), asynq.MaxRetry(3), asynq.Retention(15*time.Minute))
	if !errors.Is(err, asynq.ErrTaskIDConflict) {
		return err
	}
	info, err := q.inspector.GetTaskInfo(defaultQueue, taskID)
	if err != nil {
		return err
	}
	if info.State == asynq.TaskStateArchived {
		return errx.BroadcastTaskArchived
	}
	return nil
}

func BroadcastHandler(jobService contracts.BroadcastJobService) TaskHandler {
	return TaskHandler{Type: TypeBroadcastSendBatch, Handler: func(ctx context.Context, task *asynq.Task) error {
		var job dto.SendBroadcastJob
		if err := json.Unmarshal(task.Payload(), &job); err != nil || job.BatchID == uuid.Nil {
			return fmt.Errorf("invalid broadcast batch payload: %w", asynq.SkipRetry)
		}
		err := jobService.SendBatch(ctx, job.BatchID)
		if errors.Is(err, errx.NotFound) {
			return fmt.Errorf("broadcast batch missing: %w", asynq.SkipRetry)
		}
		return err
	}}
}
