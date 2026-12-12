package scheduler

import (
	"context"
	"time"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/queue"
)

func newHazardJobs(hazardJobService contracts.HazardJobService) []queue.ScheduledJob {
	handler := func(feed string) func(context.Context) error {
		return func(ctx context.Context) error { return hazardJobService.SyncHazardFeed(ctx, feed) }
	}
	var jobs []queue.ScheduledJob
	for _, feed := range []struct {
		task, spec string
		handler    func(context.Context) error
	}{
		{queue.TypeScheduledSyncVolcanoes, "@every 10m", handler("volcanoes")},
		{queue.TypeScheduledSyncEarthquakes, "@every 2m", handler("earthquakes")},
		{queue.TypeScheduledSyncGroundMovements, "@every 2m", handler("ground-movements")},
	} {
		jobs = append(jobs, queue.ScheduledJob{Type: feed.task, Spec: feed.spec, Timeout: time.Minute, Retention: time.Hour, RunOnStart: true,
			Handler: feed.handler})
	}
	return jobs
}
