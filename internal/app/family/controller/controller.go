package controller

import (
	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type familyController struct{ familyService contracts.FamilyService }

func InitFamilyController(router fiber.Router, familyService contracts.FamilyService, middleware *middlewares.Middleware) {
	c := &familyController{familyService: familyService}
	router.Get("/families", middleware.RequireMobileAuth(), c.listFamilies)
	router.Get("/families/:id/map", middleware.RequireMobileAuth(), c.getFamilyMap)
}
