package controller

import (
	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type broadcastController struct {
	broadcastService contracts.BroadcastService
}

func InitBroadcastController(router fiber.Router, broadcastService contracts.BroadcastService, middleware *middlewares.Middleware) {
	c := &broadcastController{broadcastService: broadcastService}
	group := router.Group("/operator/broadcasts", middleware.RequireOperatorAuth())
	group.Post("/preview", middleware.RequireOperatorOrigin(), c.createPreview)
	group.Post("/", middleware.RequireOperatorOrigin(), c.confirm)
	group.Get("/:id", c.getBatch)
}
