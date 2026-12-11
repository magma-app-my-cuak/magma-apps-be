package controller

import (
	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type safetyController struct{ safetyService contracts.SafetyService }

func InitSafetyController(router fiber.Router, safetyService contracts.SafetyService, middleware *middlewares.Middleware) {
	c := &safetyController{safetyService: safetyService}
	router.Post("/families/:id/checkins", middleware.RequireMobileAuth(), c.checkIn)
	router.Post("/families/:id/sos", middleware.RequireMobileAuth(), c.startSOS)
	router.Post("/sos/:id/resolve", middleware.RequireMobileAuth(), c.resolveSOS)
}
