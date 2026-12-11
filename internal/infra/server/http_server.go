package server

import (
	"context"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/session"
)

type Pinger interface {
	PingContext(context.Context) error
}

type httpServer struct {
	app            *fiber.App
	operatorOrigin string
}

func NewHTTPServer(operatorOrigin string) *httpServer {
	app := fiber.New(fiber.Config{
		ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second,
		ErrorHandler: response.Error,
	})
	return &httpServer{app: app, operatorOrigin: operatorOrigin}
}

func (s *httpServer) GetApp() *fiber.App {
	return s.app
}

func (s *httpServer) MountMiddlewares() {
	s.app.Use(middlewares.RequestID())
	s.app.Use(middlewares.RecoverConfig())
	s.app.Use(middlewares.RequestIDContext())
	s.app.Use(middlewares.Timeout(30 * time.Second))
	s.app.Use(middlewares.LoggerConfig())
	s.app.Use(middlewares.Helmet())
	s.app.Use(middlewares.Compress())
	s.app.Use("/api/v1", middlewares.NoStore())
	if s.operatorOrigin != "" {
		s.app.Use(session.OperatorPath, middlewares.Cors(s.operatorOrigin))
	}
}

func (s *httpServer) MountOperationalRoutes(db Pinger) {
	s.app.Get("/healthz", func(c fiber.Ctx) error {
		return response.SendResponse(c, http.StatusOK, fiber.Map{"status": "ok"})
	})
	s.app.Get("/readyz", func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			return response.SendResponse(c, http.StatusServiceUnavailable, fiber.Map{"status": "unavailable"})
		}
		return response.SendResponse(c, http.StatusOK, fiber.Map{"status": "ready"})
	})
	s.app.Get("/metrics", adaptor.HTTPHandler(promhttp.Handler()))
}
