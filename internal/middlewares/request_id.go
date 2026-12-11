package middlewares

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

type requestIDKey struct{}

func RequestID() fiber.Handler {
	return requestid.New()
}

func RequestIDContext() fiber.Handler {
	return func(ctx fiber.Ctx) error {
		requestID := strings.Clone(requestid.FromContext(ctx))
		ctx.SetContext(context.WithValue(ctx.Context(), requestIDKey{}, requestID))
		return ctx.Next()
	}
}

func RequestIDFromContext(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDKey{}).(string)
	return requestID
}
