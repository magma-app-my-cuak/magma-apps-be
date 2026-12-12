package queue

import (
	"slices"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
)

type queueMetrics struct {
	inspector *asynq.Inspector
	up        *prometheus.Desc
	depth     *prometheus.Desc
	oldest    *prometheus.Desc
}

func newQueueMetrics(inspector *asynq.Inspector) *queueMetrics {
	return &queueMetrics{
		inspector: inspector,
		up:        prometheus.NewDesc("cuak_worker_queue_stats_up", "Whether queue statistics were read successfully.", []string{"queue"}, nil),
		depth:     prometheus.NewDesc("cuak_worker_queue_tasks", "Tasks currently in each queue state.", []string{"queue", "state"}, nil),
		oldest:    prometheus.NewDesc("cuak_worker_queue_oldest_pending_seconds", "Age of the oldest pending job in each queue.", []string{"queue"}, nil),
	}
}

func (c *queueMetrics) Describe(metrics chan<- *prometheus.Desc) {
	metrics <- c.up
	metrics <- c.depth
	metrics <- c.oldest
}

func (c *queueMetrics) Collect(metrics chan<- prometheus.Metric) {
	queues, err := c.inspector.Queues()
	for _, name := range []string{ScheduledQueue, defaultQueue} {
		if err != nil {
			metrics <- prometheus.MustNewConstMetric(c.up, prometheus.GaugeValue, 0, name)
			continue
		}
		info := &asynq.QueueInfo{}
		if slices.Contains(queues, name) {
			queueInfo, err := c.inspector.GetQueueInfo(name)
			if err != nil {
				metrics <- prometheus.MustNewConstMetric(c.up, prometheus.GaugeValue, 0, name)
				continue
			}
			info = queueInfo
		}
		metrics <- prometheus.MustNewConstMetric(c.up, prometheus.GaugeValue, 1, name)
		metrics <- prometheus.MustNewConstMetric(c.oldest, prometheus.GaugeValue, max(0, info.Latency.Seconds()), name)
		for _, state := range []struct {
			name  string
			count int
		}{
			{"pending", info.Pending}, {"active", info.Active}, {"scheduled", info.Scheduled},
			{"retry", info.Retry}, {"archived", info.Archived},
		} {
			metrics <- prometheus.MustNewConstMetric(c.depth, prometheus.GaugeValue, float64(state.count), name, state.name)
		}
	}
}
