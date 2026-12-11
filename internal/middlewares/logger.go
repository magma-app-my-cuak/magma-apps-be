package middlewares

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func LoggerConfig() fiber.Handler {
	return func(ctx fiber.Ctx) error {
		start := time.Now()
		err := ctx.Next()
		if ctx.Method() == fiber.MethodOptions {
			return err
		}
		status := ctx.Response().StatusCode()
		if err != nil {
			status = response.StatusCode(err)
		}
		level := zerolog.InfoLevel
		switch {
		case status >= fiber.StatusInternalServerError:
			level = zerolog.ErrorLevel
		case status >= fiber.StatusBadRequest:
			level = zerolog.WarnLevel
		}
		log.WithLevel(level).
			Str("request_id", RequestIDFromContext(ctx.Context())).Str("method", ctx.Method()).Str("route", ctx.Route().Path).
			Int("status", status).Int64("latency_ms", time.Since(start).Milliseconds()).Msg("[HTTP] Request completed")
		return err
	}
}
