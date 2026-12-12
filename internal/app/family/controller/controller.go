package controller

import (
	"github.com/gofiber/fiber/v3"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
)

type familyController struct{ familyService contracts.FamilyService }

func InitFamilyController(router fiber.Router, familyService contracts.FamilyService, middleware *middlewares.Middleware) {
	RegisterFamilyRoutes(router, familyService, middleware)
}

func RegisterFamilyRoutes(router fiber.Router, familyService contracts.FamilyService, middleware *middlewares.Middleware) {
	c := &familyController{familyService: familyService}
	auth := middleware.RequireMobileAuth()

	router.Post("/families", auth, c.createFamily)
	router.Get("/families", auth, c.listFamilies)
	router.Post("/families/join", auth, middleware.RateLimitJoin(), c.joinFamily)
	router.Get("/families/:id", auth, c.getFamily)
	router.Post("/families/:id/invite/rotate", auth, c.rotateInvite)
	router.Patch("/families/:id/members/:user_id", auth, c.updateMemberRole)
	router.Delete("/families/:id/members/:user_id", auth, c.removeMember)
	router.Get("/families/:id/places", auth, c.listPlaces)
	router.Post("/families/:id/places", auth, c.createPlace)
	router.Delete("/families/:id/places/:place_id", auth, c.deletePlace)
	router.Post("/families/:id/pings", auth, c.createPing)
	router.Get("/families/:id/timeline", auth, c.getTimeline)
	router.Get("/families/:id/map", auth, c.getFamilyMap)
}
