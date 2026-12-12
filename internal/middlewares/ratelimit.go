package middlewares

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

func (m *Middleware) RateLimitLogin() fiber.Handler {
	if m == nil || m.loginLimiter == nil {
		return newLoginLimiter()
	}
	return m.loginLimiter
}

func (m *Middleware) RateLimitJoin() fiber.Handler {
	if m == nil || m.joinLimiter == nil {
		return newJoinLimiter()
	}
	return m.joinLimiter
}

func newLoginLimiter() fiber.Handler {
	return limiter.New(limiter.Config{
		Max: 15, Expiration: time.Minute,
		LimitReached: func(fiber.Ctx) error { return fiber.ErrTooManyRequests },
	})
}

func newJoinLimiter() fiber.Handler {
	return limiter.New(limiter.Config{
		Max: 12, Expiration: time.Minute,
		LimitReached: func(fiber.Ctx) error { return fiber.ErrTooManyRequests },
	})
}
