package middlewares

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/session"
)

type mobileUserKey struct{}
type operatorKey struct{}

func (m *Middleware) RequireMobileAuth() fiber.Handler {
	return func(ctx fiber.Ctx) error {
		scheme, token, ok := strings.Cut(ctx.Get(fiber.HeaderAuthorization), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") {
			return errx.Unauthorized
		}
		userID, err := m.identityAuth.MobileUser(token)
		if err != nil {
			return err
		}
		fiber.Locals(ctx, mobileUserKey{}, userID)
		return ctx.Next()
	}
}

func (m *Middleware) RequireOperatorAuth() fiber.Handler {
	return func(ctx fiber.Ctx) error {
		operator, err := m.identityAuth.Operator(ctx.Context(), session.OperatorToken(ctx))
		if err != nil {
			return err
		}
		fiber.Locals(ctx, operatorKey{}, operator)
		return ctx.Next()
	}
}

func MobileUserID(ctx fiber.Ctx) uuid.UUID {
	return fiber.Locals[uuid.UUID](ctx, mobileUserKey{})
}

func Operator(ctx fiber.Ctx) dto.Operator {
	return fiber.Locals[dto.Operator](ctx, operatorKey{})
}
