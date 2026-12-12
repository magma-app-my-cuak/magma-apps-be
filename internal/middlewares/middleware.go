package middlewares

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
)

type IdentityAuthenticator interface {
	MobileUser(string) (uuid.UUID, error)
	Operator(context.Context, string) (dto.Operator, error)
}

type Middleware struct {
	identityAuth   IdentityAuthenticator
	operatorOrigin string
	loginLimiter   fiber.Handler
	joinLimiter    fiber.Handler
}

func NewMiddleware(identityAuth IdentityAuthenticator, operatorOrigin string) *Middleware {
	return &Middleware{
		identityAuth:   identityAuth,
		operatorOrigin: strings.TrimSuffix(operatorOrigin, "/"),
		loginLimiter:   newLoginLimiter(),
		joinLimiter:    newJoinLimiter(),
	}
}
