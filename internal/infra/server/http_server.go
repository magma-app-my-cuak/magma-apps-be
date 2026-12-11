package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Pinger interface {
	PingContext(context.Context) error
}

func NewHTTPServer(db Pinger) *fiber.App {
	app := fiber.New(fiber.Config{
		ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second,
		ErrorHandler: func(c fiber.Ctx, err error) error {
			status := http.StatusInternalServerError
			var httpErr *fiber.Error
			if errors.As(err, &httpErr) {
				status = httpErr.Code
			}
			return respond(c, status, fiber.Map{"error": fiber.Map{"code": status, "message": http.StatusText(status)}})
		},
	})
	app.Use(requestid.New(), recover.New())
	app.Get("/healthz", func(c fiber.Ctx) error {
		return respond(c, http.StatusOK, fiber.Map{"status": "ok"})
	})
	app.Get("/readyz", func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			return respond(c, http.StatusServiceUnavailable, fiber.Map{"status": "unavailable"})
		}
		return respond(c, http.StatusOK, fiber.Map{"status": "ready"})
	})
	app.Get("/metrics", adaptor.HTTPHandler(promhttp.Handler()))
	return app
}

func respond(c fiber.Ctx, status int, payload fiber.Map) error {
	return c.Status(status).JSON(fiber.Map{"request_id": requestid.FromContext(c), "payload": payload})
}
