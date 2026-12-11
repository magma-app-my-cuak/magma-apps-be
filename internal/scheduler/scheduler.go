package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/magma-apps/magma-apps-be/internal/queue"
)

type DatabasePinger interface {
	PingContext(context.Context) error
}

func NewJobs(db DatabasePinger, cache redis.Cmdable) []queue.ScheduledJob {
	return []queue.ScheduledJob{{
		Type: "scheduled:check_dependencies", Spec: "@every 10s", Timeout: 5 * time.Second,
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
	}}
}
