package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog/log"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	broadcastRepo "github.com/magma-apps/magma-apps-be/internal/app/broadcast/repository"
	broadcastSvc "github.com/magma-apps/magma-apps-be/internal/app/broadcast/service"
	hazardRepo "github.com/magma-apps/magma-apps-be/internal/app/hazard/repository"
	hazardSvc "github.com/magma-apps/magma-apps-be/internal/app/hazard/service"
	locationRepo "github.com/magma-apps/magma-apps-be/internal/app/location/repository"
	locationSvc "github.com/magma-apps/magma-apps-be/internal/app/location/service"
	monitoringRepo "github.com/magma-apps/magma-apps-be/internal/app/monitoring/repository"
	monitoringSvc "github.com/magma-apps/magma-apps-be/internal/app/monitoring/service"
	notificationRepo "github.com/magma-apps/magma-apps-be/internal/app/notification/repository"
	notificationSvc "github.com/magma-apps/magma-apps-be/internal/app/notification/service"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
	"github.com/magma-apps/magma-apps-be/internal/infra/env"
	"github.com/magma-apps/magma-apps-be/internal/infra/redis"
	"github.com/magma-apps/magma-apps-be/internal/queue"
	"github.com/magma-apps/magma-apps-be/internal/scheduler"
	"github.com/magma-apps/magma-apps-be/pkg/firebase"
	"github.com/magma-apps/magma-apps-be/pkg/magma"
	"github.com/magma-apps/magma-apps-be/pkg/sms"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Error().Err(err).Msg("[Worker] Process stopped")
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg := env.AppEnv
	if err := cfg.Validate(); err != nil {
		return err
	}
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	db, err := database.NewWorkerPgsqlConn(startup, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	clients := redis.NewClients(cfg)
	defer clients.Close()
	if err := clients.Queue.Ping(startup).Err(); err != nil {
		return err
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(prometheus.NewGoCollector())
	dbGetter := database.NewDBGetter(db)
	transactor := database.NewTransactor(db)
	fcmClient, err := firebase.NewFCMClient(cfg.FCMServiceAccountJSON, cfg.FCMServiceAccountPath)
	if err != nil {
		return err
	}
	notificationJobService := notificationSvc.NewNotificationJobService(
		notificationRepo.NewNotificationRepository(dbGetter),
		queue.NewNotificationQueue(clients.Queue),
		fcmClient,
	)
	locationJobService := locationSvc.NewLocationJobService(locationRepo.NewLocationRepository(dbGetter))
	var hazardJobService contracts.HazardJobService
	if cfg.MagmaAppID != "" {
		client := magma.NewClient(magma.BaseURL, cfg.MagmaAppID, cfg.MagmaSecretKey)
		hazardJobService = hazardSvc.NewHazardJobServiceWithTransactor(hazardRepo.NewHazardRepository(dbGetter), client, transactor)
	}
	simulator, err := sms.NewSimulator(cfg.BroadcastMockOutcome)
	if err != nil {
		return err
	}
	demoMode := cfg.DemoMode && cfg.AppEnv == "development"
	hazardService := hazardSvc.NewHazardService(hazardRepo.NewHazardRepository(dbGetter), demoMode)
	monitoringService := monitoringSvc.NewMonitoringService(monitoringRepo.NewMonitoringRepository(dbGetter, demoMode), hazardService)
	broadcastJobService := broadcastSvc.NewBroadcastJobService(broadcastRepo.NewBroadcastRepository(dbGetter),
		monitoringService, queue.NewBroadcastQueue(clients.Queue), simulator, transactor, cfg.MobileJWTSecret)
	jobs := scheduler.NewJobs(db, clients.Cache, locationJobService, hazardJobService, broadcastJobService, notificationJobService)
	worker, err := queue.NewWorker(
		clients.Queue,
		cfg.WorkerConcurrency,
		jobs,
		registry,
		queue.BroadcastHandler(broadcastJobService),
		queue.NotificationHandler(notificationJobService),
	)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.WorkerMetricsAddr)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := worker.Start(); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	serveErrors := make(chan error, 1)
	go func() { serveErrors <- server.Serve(listener) }()
	log.Info().Str("metrics_address", listener.Addr().String()).Msg("[Worker] Consumer and scheduler started")
	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-serveErrors:
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
	}
	worker.Shutdown()
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	return errors.Join(serveErr, server.Shutdown(shutdown))
}
