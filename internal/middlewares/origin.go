package middlewares

import (
	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func (m *Middleware) RequireOperatorOrigin() fiber.Handler {
	return func(ctx fiber.Ctx) error {
		origin := m.operatorOrigin
		if origin == "" {
			origin = ctx.BaseURL()
		}
		if ctx.Get(fiber.HeaderOrigin) != origin {
			return errx.Forbidden
		}
		return ctx.Next()
	}
}
