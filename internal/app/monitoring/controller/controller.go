package controller

import (
	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type monitoringController struct {
	monitoringService contracts.MonitoringService
}

func InitMonitoringController(router fiber.Router, monitoringService contracts.MonitoringService, mw *middlewares.Middleware) {
	c := &monitoringController{monitoringService: monitoringService}
	operator := router.Group("/operator")
	operator.Get("/dashboard", mw.RequireOperatorAuth(), c.dashboard)
	operator.Get("/map", mw.RequireOperatorAuth(), c.mapView)
	operator.Get("/families", mw.RequireOperatorAuth(), c.families)
	operator.Get("/families/:id", mw.RequireOperatorAuth(), c.family)
}
