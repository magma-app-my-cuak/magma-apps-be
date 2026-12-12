package broadcast_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/internal/app/broadcast/service"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type outboxStore struct {
	contracts.BroadcastRepository
	event     entity.BroadcastOutboxEvent
	published []uuid.UUID
}

func (r *outboxStore) ClaimOutboxEvents(context.Context) ([]entity.BroadcastOutboxEvent, error) {
	return []entity.BroadcastOutboxEvent{r.event}, nil
}

func (r *outboxStore) MarkOutboxPublished(_ context.Context, eventID uuid.UUID) error {
	r.published = append(r.published, eventID)
	return nil
}

type flakyQueue struct {
	fail    error
	ids     []uuid.UUID
	batches []uuid.UUID
}

func (q *flakyQueue) EnqueueSendBatch(_ context.Context, eventID uuid.UUID, job dto.SendBroadcastJob) error {
	q.ids = append(q.ids, eventID)
	q.batches = append(q.batches, job.BatchID)
	return q.fail
}

func TestOutboxRelayPreservesUnpublishedEventOnQueueFailure(t *testing.T) {
	unavailable := errors.New("queue fixture unavailable")
	store := &outboxStore{event: entity.BroadcastOutboxEvent{ID: uuid.New(), BatchID: uuid.New()}}
	producer := &flakyQueue{fail: unavailable}
	service := service.NewBroadcastJobService(store, nil, producer, nil, database.Transactor{}, "")
	if err := service.PublishOutbox(context.Background()); !errors.Is(err, unavailable) {
		t.Fatalf("expected enqueue error, got %v", err)
	}
	if len(store.published) != 0 {
		t.Fatal("failed enqueue marked the event published")
	}
	producer.fail = nil
	if err := service.PublishOutbox(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.published) != 1 || len(producer.ids) != 2 || store.published[0] != store.event.ID ||
		producer.ids[0] != store.event.ID || producer.ids[1] != store.event.ID ||
		producer.batches[0] != store.event.BatchID || producer.batches[1] != store.event.BatchID {
		t.Fatal("relay did not republish the same outbox event and batch")
	}
}
