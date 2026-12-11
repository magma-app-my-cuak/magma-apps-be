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

func NewJobs(db DatabasePinger, cache redis.Cmdable, locationJobService contracts.LocationJobService) []queue.ScheduledJob {
	return []queue.ScheduledJob{{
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
}
