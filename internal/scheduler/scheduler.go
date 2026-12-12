package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/queue"
)

type DatabasePinger interface {
	PingContext(context.Context) error
}

func NewJobs(db DatabasePinger, cache redis.Cmdable, locationJobService contracts.LocationJobService, hazardJobService contracts.HazardJobService, broadcastJobService contracts.BroadcastJobService, notificationJobService contracts.NotificationJobService) []queue.ScheduledJob {
	jobs := []queue.ScheduledJob{{
		Type: queue.TypeScheduledCheckDependencies, Spec: "@every 10s", Timeout: 5 * time.Second,
		Retention: time.Minute,
		Handler: func(ctx context.Context) error {
			if err := db.PingContext(ctx); err != nil {
				return fmt.Errorf("database probe: %w", err)
			}
			if err := cache.Ping(ctx).Err(); err != nil {
				return fmt.Errorf("cache probe: %w", err)
			}
			return nil
		},
	}, {
		Type: queue.TypeScheduledCleanupLocations, Spec: "0 * * * *", Timeout: time.Minute,
		Retention: time.Hour, Handler: locationJobService.CleanLocationHistory,
	}}
	if hazardJobService != nil {
		jobs = append(jobs, newHazardJobs(hazardJobService)...)
	}
	if broadcastJobService != nil {
		jobs = append(jobs, queue.ScheduledJob{
			Type: queue.TypeScheduledPublishOutbox, Spec: "@every 5s", Timeout: 15 * time.Second,
			Retention: time.Minute, Handler: broadcastJobService.PublishOutbox,
		})
	}
	if notificationJobService != nil {
		jobs = append(jobs, queue.ScheduledJob{
			Type: queue.TypeScheduledPublishNotifications, Spec: "@every 5s", Timeout: 15 * time.Second,
			Retention: time.Minute, Handler: notificationJobService.PublishOutbox,
		})
	}
	return jobs
}
