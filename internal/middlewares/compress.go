package middlewares

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
)

func Compress() fiber.Handler {
	return compress.New(compress.Config{
		Level: compress.LevelDefault,
		Next: func(ctx fiber.Ctx) bool {
			return strings.HasSuffix(strings.ToLower(strings.TrimSuffix(ctx.Path(), "/")), "/auth/login")
		},
	})
}
