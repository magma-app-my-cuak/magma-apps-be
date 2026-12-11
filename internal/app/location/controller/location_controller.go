package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func (c *locationController) storeLocations(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	var req dto.StoreLocationsRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	res, err := c.locationService.StoreLocations(ctx.Context(), userID, req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, res)
}
