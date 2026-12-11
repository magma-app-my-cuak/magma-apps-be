package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func (c *familyController) listFamilies(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	families, err := c.familyService.ListFamilies(ctx.Context(), userID)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"families": families})
}

func (c *familyController) getFamilyMap(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	familyID, err := uuid.Parse(ctx.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	members, err := c.familyService.GetFamilyMap(ctx.Context(), userID, familyID, ctx.Query("context_id"))
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"family_id": familyID, "members": members})
}
