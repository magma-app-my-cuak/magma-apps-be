package middlewares

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

func (m *Middleware) RateLimitLogin() fiber.Handler {
	return m.loginLimiter
}

func newLoginLimiter() fiber.Handler {
	return limiter.New(limiter.Config{
		Max: 15, Expiration: time.Minute,
		LimitReached: func(fiber.Ctx) error { return fiber.ErrTooManyRequests },
	})
}
