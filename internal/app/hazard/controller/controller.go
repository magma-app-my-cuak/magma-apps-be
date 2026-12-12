package controller

import (
	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type hazardController struct {
	hazardService contracts.HazardService
}

func InitHazardController(router fiber.Router, hazardService contracts.HazardService, mw *middlewares.Middleware) {
	c := &hazardController{hazardService: hazardService}
	router.Get("/operator/hazard-layers", mw.RequireOperatorAuth(), c.hazardLayers)
	for _, feed := range []string{"volcanoes", "earthquakes", "ground-movements"} {
		router.Get("/hazards/"+feed, mw.RequireMobileAuth(), c.hazardFeed(feed))
	}
}
