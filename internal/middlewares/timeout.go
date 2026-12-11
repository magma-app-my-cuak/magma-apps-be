package middlewares

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
)

func Timeout(timeout time.Duration) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		requestCtx, cancel := context.WithTimeout(ctx.Context(), timeout)
		defer cancel()
		ctx.SetContext(requestCtx)
		return ctx.Next()
	}
}
