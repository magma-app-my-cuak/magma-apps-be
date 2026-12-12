package main

import (
	"context"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog/log"

	"github.com/magma-apps/magma-apps-be/internal/infra/database"
	"github.com/magma-apps/magma-apps-be/internal/infra/env"
	"github.com/magma-apps/magma-apps-be/internal/infra/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Error().Err(err).Msg("[API] Process stopped")
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg := env.AppEnv
	if err := cfg.Validate(); err != nil {
		return err
	}
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	db, err := database.NewPgsqlConn(startup, cfg)
	cancel()
	if err != nil {
		return err
	}
	defer db.Close()

	httpServer := server.NewHTTPServer(cfg.OperatorWebOrigin)
	httpServer.MountMiddlewares()
	httpServer.MountOperationalRoutes(db)
	httpServer.MountDocumentationRoutes()
	httpServer.MountRoutes(db, cfg)
	return httpServer.GetApp().Listen(cfg.HTTPAddr, fiber.ListenConfig{
		GracefulContext: ctx, ShutdownTimeout: 15 * time.Second, DisableStartupMessage: true,
		ListenerAddrFunc: func(addr net.Addr) { log.Info().Str("address", addr.String()).Msg("[API] Listening") },
	})
}
