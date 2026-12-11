package queue_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"

	"github.com/magma-apps/magma-apps-be/internal/queue"
)

func TestSchedulerDispatchesJobToWorker(t *testing.T) {
	redisServer := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: redisServer.Addr(), DB: 1})
	t.Cleanup(func() { _ = client.Close() })
	runs := make(chan struct{}, 1)
	registry := prometheus.NewRegistry()
	worker, err := queue.NewWorker(client, 1, []queue.ScheduledJob{{
		Type: "scheduled:test_probe", Spec: "@every 1s", Timeout: 3 * time.Second,
		Retention: time.Minute,
		Handler: func(context.Context) error {
			select {
			case runs <- struct{}{}:
			default:
			}
			return nil
		},
	}}, registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(worker.Shutdown)
	select {
	case <-runs:
	case <-time.After(10 * time.Second):
		t.Fatal("scheduled task did not reach the consumer")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		families, err := registry.Gather()
		if err != nil {
			t.Fatal(err)
		}
		for _, family := range families {
			if family.GetName() == "cuak_worker_job_runs_total" && family.Metric[0].GetCounter().GetValue() >= 1 {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("worker did not record the job result in metrics")
}
