package response

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog/log"

	"github.com/magma-apps/magma-apps-be/domain/errx"
)

func SendResponse(c fiber.Ctx, status int, payload any) error {
	return c.Status(status).JSON(fiber.Map{"request_id": requestid.FromContext(c), "payload": payload})
}

func Error(c fiber.Ctx, err error) error {
	status, message := resolveError(err)
	if status == http.StatusInternalServerError {
		event := log.Error().Str("request_id", requestid.FromContext(c)).Str("error_type", fmt.Sprintf("%T", err))
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			event.Str("sqlstate", pgErr.SQLState())
		}
		event.Msg("[API] Request failed")
	}
	return SendResponse(c, status, fiber.Map{"error": fiber.Map{"code": status, "message": message}})
}

func StatusCode(err error) int {
	status, _ := resolveError(err)
	return status
}

func resolveError(err error) (int, string) {
	var invalid errx.Invalid
	var fiberErr *fiber.Error
	status, message := http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError)
	switch {
	case errors.As(err, &invalid):
		status, message = http.StatusUnprocessableEntity, invalid.Error()
	case errors.Is(err, errx.Unauthorized):
		status, message = http.StatusUnauthorized, errx.Unauthorized.Error()
	case errors.Is(err, errx.Forbidden):
		status, message = http.StatusForbidden, errx.Forbidden.Error()
	case errors.Is(err, errx.NotFound):
		status, message = http.StatusNotFound, errx.NotFound.Error()
	case errors.Is(err, errx.BroadcastPreviewChanged):
		status, message = http.StatusConflict, errx.BroadcastPreviewChanged.Error()
	case errors.Is(err, errx.Conflict):
		status, message = http.StatusConflict, errx.Conflict.Error()
	case errors.Is(err, errx.BroadcastUnavailable):
		status, message = http.StatusServiceUnavailable, errx.BroadcastUnavailable.Error()
	case errors.Is(err, errx.Unavailable):
		status, message = http.StatusServiceUnavailable, errx.Unavailable.Error()
	case errors.As(err, &fiberErr):
		status, message = fiberErr.Code, http.StatusText(fiberErr.Code)
	}
	return status, message
}

func Decode(c fiber.Ctx, target any) error {
	if err := c.Bind().JSON(target); err != nil {
		return fiber.ErrBadRequest
	}
	return nil
}
