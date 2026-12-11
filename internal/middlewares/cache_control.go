package middlewares

import "github.com/gofiber/fiber/v3"

func NoStore() fiber.Handler {
	return func(ctx fiber.Ctx) error {
		ctx.Set(fiber.HeaderCacheControl, "no-store")
		return ctx.Next()
	}
}
