package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func (c *safetyController) checkIn(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	var req dto.CheckInRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	familyID, err := uuid.Parse(ctx.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	res, err := c.safetyService.CheckIn(ctx.Context(), userID, familyID, ctx.Get("Idempotency-Key"), req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusCreated, res)
}

func (c *safetyController) startSOS(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	var point dto.Point
	if err := response.Decode(ctx, &point); err != nil {
		return err
	}
	familyID, err := uuid.Parse(ctx.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	res, err := c.safetyService.StartSOS(ctx.Context(), userID, familyID, ctx.Get("Idempotency-Key"), point)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusCreated, res)
}

func (c *safetyController) resolveSOS(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	sosID, err := uuid.Parse(ctx.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	res, err := c.safetyService.ResolveSOS(ctx.Context(), userID, sosID, ctx.Get("Idempotency-Key"))
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}
