package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func (c *familyController) listPlaces(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	places, err := c.familyService.ListPlaces(ctx.Context(), userID, familyID)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"places": places})
}

func (c *familyController) createPlace(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	var req dto.CreatePlaceRequest
	if err := response.Decode(ctx, &req); err != nil {
		return err
	}
	place, err := c.familyService.CreatePlace(ctx.Context(), userID, familyID, req)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusCreated, place)
}

func (c *familyController) deletePlace(ctx fiber.Ctx) error {
	userID := middlewares.MobileUserID(ctx)
	familyID, err := parseUUIDParam(ctx, "id")
	if err != nil {
		return err
	}
	placeID, err := parseUUIDParam(ctx, "place_id")
	if err != nil {
		return err
	}
	status, err := c.familyService.DeletePlace(ctx.Context(), userID, familyID, placeID)
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, status)
}
