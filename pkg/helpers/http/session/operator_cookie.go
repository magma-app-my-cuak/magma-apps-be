package session

import (
	"time"

	"github.com/gofiber/fiber/v3"
)

const OperatorPath = "/api/v1/operator"

const operatorCookie = "cuak_operator"

func OperatorToken(ctx fiber.Ctx) string {
	return ctx.Cookies(operatorCookie)
}

func SetOperatorCookie(ctx fiber.Ctx, token string, expiresAt time.Time, secure bool) {
	ctx.Cookie(&fiber.Cookie{Name: operatorCookie, Value: token, Path: OperatorPath, Expires: expiresAt,
		HTTPOnly: true, Secure: secure, SameSite: fiber.CookieSameSiteLaxMode})
}

func ClearOperatorCookie(ctx fiber.Ctx, secure bool) {
	ctx.Cookie(&fiber.Cookie{Name: operatorCookie, Path: OperatorPath, Expires: time.Unix(1, 0), MaxAge: -1,
		HTTPOnly: true, Secure: secure, SameSite: fiber.CookieSameSiteLaxMode})
}
