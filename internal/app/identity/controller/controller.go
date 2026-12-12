package controller

import (
	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type identityController struct {
	identityService contracts.IdentityService
	secureCookie    bool
}

func InitIdentityController(router fiber.Router, identityService contracts.IdentityService, middleware *middlewares.Middleware, secureCookie bool) {
	c := &identityController{identityService: identityService, secureCookie: secureCookie}
	router.Post("/auth/login", middleware.RateLimitLogin(), c.loginMobile)
	c.registerProfileRoutes(router, middleware)
	operator := router.Group("/operator")
	operator.Post("/auth/login", middleware.RequireOperatorOrigin(), middleware.RateLimitLogin(), c.loginOperator)
	operator.Post("/auth/logout", middleware.RequireOperatorOrigin(), c.logoutOperator)
	operator.Get("/me", middleware.RequireOperatorAuth(), c.getOperator)
	operator.Get("/regions", middleware.RequireOperatorAuth(), c.listOperatorRegions)
}

func (c *identityController) registerProfileRoutes(router fiber.Router, middleware *middlewares.Middleware) {
	router.Get("/me", middleware.RequireMobileAuth(), c.getProfile)
	router.Patch("/me", middleware.RequireMobileAuth(), c.updateProfile)
	router.Post("/me/devices", middleware.RequireMobileAuth(), c.registerDevice)
}
