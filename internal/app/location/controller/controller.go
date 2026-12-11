package controller

import (
	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type locationController struct{ locationService contracts.LocationService }

func InitLocationController(router fiber.Router, locationService contracts.LocationService, middleware *middlewares.Middleware) {
	c := &locationController{locationService: locationService}
	router.Post("/locations", middleware.RequireMobileAuth(), c.storeLocations)
}
