package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/errx"
	"github.com/magma-apps/magma-apps-be/internal/app/family/validate"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func (c *familyController) createPing(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	var req dto.CreatePingRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	ping, err := c.familyService.CreatePing(ctx.Context(), userID, familyID, req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusCreated, ping)
}

func (c *familyController) getTimeline(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	limit, ok := validate.ParsePositiveIntRange(ctx.Query("limit"), 50, 1, 100)
	if !ok {
		return errx.Invalid("limit must be between 1 and 100")
	}
	events, err := c.familyService.GetTimeline(ctx.Context(), userID, familyID, limit)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"events": events})
}
