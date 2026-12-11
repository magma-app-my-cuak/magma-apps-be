package middlewares

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
)

func Cors(operatorOrigin string) fiber.Handler {
	config := cors.Config{
		AllowOrigins:     []string{strings.TrimSuffix(operatorOrigin, "/")},
		AllowCredentials: true,
		AllowMethods:     []string{fiber.MethodGet, fiber.MethodPost, fiber.MethodOptions},
		AllowHeaders:     []string{fiber.HeaderContentType, fiber.HeaderAccept, fiber.HeaderOrigin, fiber.HeaderXRequestID, "Idempotency-Key"},
		ExposeHeaders:    []string{fiber.HeaderXRequestID, fiber.HeaderRetryAfter},
	}
	return cors.New(config)
}
