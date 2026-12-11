package queue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

const ScheduledQueue = "scheduled"

type ScheduledJob struct {
	Type      string
	Spec      string
	Timeout   time.Duration
	MaxRetry  int
	Retention time.Duration
	Handler   func(context.Context) error
}

type Worker struct {
	server    *asynq.Server
	scheduler *asynq.Scheduler
	mux       *asynq.ServeMux
}

func NewWorker(client redis.UniversalClient, concurrency int, jobs []ScheduledJob, metrics prometheus.Registerer) (*Worker, error) {
	mux := asynq.NewServeMux()
	scheduler := asynq.NewSchedulerFromRedisClient(client, &asynq.SchedulerOpts{
		Location: time.UTC,
		PostEnqueueFunc: func(_ *asynq.TaskInfo, err error) {
			if err != nil && !errors.Is(err, asynq.ErrDuplicateTask) {
				log.Warn().Err(err).Msg("[Scheduler] Enqueue failed")
			}
		},
	})
	registered := make(map[string]bool, len(jobs))
	for _, job := range jobs {
		if job.Type == "" || job.Handler == nil || job.Timeout <= 0 || registered[job.Type] {
			return nil, fmt.Errorf("invalid scheduled job %q", job.Type)
		}
		if _, err := scheduler.Register(job.Spec, asynq.NewTask(job.Type, nil),
			asynq.Queue(ScheduledQueue), asynq.Timeout(job.Timeout), asynq.Unique(job.Timeout),
			asynq.MaxRetry(job.MaxRetry), asynq.Retention(job.Retention)); err != nil {
			return nil, fmt.Errorf("register schedule %q: %w", job.Type, err)
		}
		registered[job.Type] = true
		mux.HandleFunc(job.Type, func(ctx context.Context, _ *asynq.Task) error { return job.Handler(ctx) })
	}
	jobRuns := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "cuak_worker_job_runs_total", Help: "Completed job attempts by task type and outcome.",
	}, []string{"task_type", "result"})
	if err := metrics.Register(jobRuns); err != nil {
		return nil, err
	}
	mux.Use(func(next asynq.Handler) asynq.Handler {
		return asynq.HandlerFunc(func(ctx context.Context, task *asynq.Task) error {
			err := next.ProcessTask(ctx, task)
			result := "success"
			if err != nil {
				result = "error"
				log.Warn().Err(err).Str("task_type", task.Type()).Msg("[Worker] Job failed")
			}
			jobRuns.WithLabelValues(task.Type(), result).Inc()
			return err
		})
	})
	server := asynq.NewServerFromRedisClient(client, asynq.Config{
		Concurrency: concurrency, ShutdownTimeout: 50 * time.Second,
		Queues: map[string]int{ScheduledQueue: 3, "default": 2},
	})
	return &Worker{server: server, scheduler: scheduler, mux: mux}, nil
}

func (w *Worker) Start() error {
	if err := w.server.Start(w.mux); err != nil {
		return err
	}
	if err := w.scheduler.Start(); err != nil {
		w.server.Shutdown()
		return err
	}
	return nil
}

func (w *Worker) Shutdown() {
	w.scheduler.Shutdown()
	w.server.Shutdown()
}
