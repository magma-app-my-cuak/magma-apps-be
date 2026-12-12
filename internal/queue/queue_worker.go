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
	Type       string
	Spec       string
	Timeout    time.Duration
	MaxRetry   int
	Retention  time.Duration
	RunOnStart bool
	Handler    func(context.Context) error
}

type TaskHandler struct {
	Type    string
	Handler asynq.HandlerFunc
}

type Worker struct {
	server      *asynq.Server
	scheduler   *asynq.Scheduler
	mux         *asynq.ServeMux
	client      *asynq.Client
	startupJobs []ScheduledJob
}

func NewWorker(client redis.UniversalClient, concurrency int, jobs []ScheduledJob, metrics prometheus.Registerer, handlers ...TaskHandler) (*Worker, error) {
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
	var startupJobs []ScheduledJob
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
		if job.RunOnStart {
			startupJobs = append(startupJobs, job)
		}
		mux.HandleFunc(job.Type, func(ctx context.Context, _ *asynq.Task) error { return job.Handler(ctx) })
	}
	for _, handler := range handlers {
		if handler.Type == "" || handler.Handler == nil || registered[handler.Type] {
			return nil, fmt.Errorf("invalid task handler %q", handler.Type)
		}
		registered[handler.Type] = true
		mux.HandleFunc(handler.Type, handler.Handler)
	}
	jobRuns := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "cuak_worker_job_runs_total", Help: "Completed job attempts by task type and outcome.",
	}, []string{"task_type", "result"})
	if err := metrics.Register(jobRuns); err != nil {
		return nil, err
	}
	jobDuration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "cuak_worker_job_duration_seconds", Help: "Worker execution time by task type and outcome.",
		Buckets: []float64{0.005, 0.025, 0.1, 0.5, 1, 5, 15, 30, 60, 120},
	}, []string{"task_type", "result"})
	if err := metrics.Register(jobDuration); err != nil {
		return nil, err
	}
	if err := metrics.Register(newQueueMetrics(asynq.NewInspectorFromRedisClient(client))); err != nil {
		return nil, err
	}
	mux.Use(func(next asynq.Handler) asynq.Handler {
		return asynq.HandlerFunc(func(ctx context.Context, task *asynq.Task) error {
			started := time.Now()
			err := next.ProcessTask(ctx, task)
			result := "success"
			if err != nil {
				result = "error"
				log.Warn().Err(err).Str("task_type", task.Type()).Msg("[Worker] Job failed")
			}
			jobRuns.WithLabelValues(task.Type(), result).Inc()
			jobDuration.WithLabelValues(task.Type(), result).Observe(time.Since(started).Seconds())
			return err
		})
	})
	server := asynq.NewServerFromRedisClient(client, asynq.Config{
		Concurrency: concurrency, ShutdownTimeout: 50 * time.Second,
		Queues: map[string]int{ScheduledQueue: 3, defaultQueue: 2},
	})
	return &Worker{server: server, scheduler: scheduler, mux: mux, client: asynq.NewClientFromRedisClient(client), startupJobs: startupJobs}, nil
}

func (w *Worker) Start() error {
	if err := w.server.Start(w.mux); err != nil {
		return err
	}
	if err := w.scheduler.Start(); err != nil {
		w.server.Shutdown()
		return err
	}
	w.enqueueStartupJobs()
	return nil
}

func (w *Worker) enqueueStartupJobs() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, job := range w.startupJobs {
		_, err := w.client.EnqueueContext(ctx, asynq.NewTask(job.Type, nil), asynq.Queue(ScheduledQueue),
			asynq.Timeout(job.Timeout), asynq.Unique(job.Timeout), asynq.MaxRetry(job.MaxRetry), asynq.Retention(job.Retention))
		if err != nil && !errors.Is(err, asynq.ErrDuplicateTask) {
			log.Warn().Err(err).Str("task_type", job.Type).Msg("[Worker] Startup enqueue failed")
		}
	}
}

func (w *Worker) Shutdown() {
	w.scheduler.Shutdown()
	w.server.Shutdown()
}
