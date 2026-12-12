package queue_test

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"

	"github.com/magma-apps/magma-apps-be/internal/queue"
)

func TestQueueMetricsDistinguishUnavailableRedisFromEmptyQueue(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	registry := prometheus.NewRegistry()
	if _, err := queue.NewWorker(client, 1, nil, registry); err != nil {
		t.Fatal(err)
	}

	check := func(expected float64) {
		metrics, err := registry.Gather()
		if err != nil {
			t.Fatal(err)
		}
		queueStatus := 0
		for _, metric := range metrics {
			if expected == 0 && metric.GetName() == "cuak_worker_queue_tasks" {
				t.Fatal("queue depth must be omitted while statistics are unavailable")
			}
			if metric.GetName() == "cuak_worker_queue_stats_up" {
				for _, sample := range metric.GetMetric() {
					queueStatus++
					if sample.GetGauge().GetValue() != expected {
						t.Fatalf("unexpected queue statistics status: %v", sample)
					}
				}
			}
		}
		if queueStatus != 2 {
			t.Fatalf("expected status for both queues, got %d", queueStatus)
		}
	}

	check(1)
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	check(0)
}
