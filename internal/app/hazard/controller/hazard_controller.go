package controller

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/pkg/helpers/http/response"
)

func (c *hazardController) hazardFeed(feed string) fiber.Handler {
	return func(ctx fiber.Ctx) error {
		res, err := c.hazardService.GetHazardFeed(ctx.Context(), feed)
		if err != nil {
			return err
		}
		return response.SendResponse(ctx, http.StatusOK, res)
	}
}

func (c *hazardController) hazardLayers(ctx fiber.Ctx) error {
	feeds, err := c.hazardService.ListHazardFeeds(ctx.Context())
	if err != nil {
		return err
	}
	return response.SendResponse(ctx, http.StatusOK, fiber.Map{"feeds": feeds, "wms": fiber.Map{"status": "unavailable"}})
}
