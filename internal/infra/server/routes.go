package server

import (
	"github.com/jmoiron/sqlx"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	familyCtr "github.com/magma-apps/magma-apps-be/internal/app/family/controller"
	familyRepo "github.com/magma-apps/magma-apps-be/internal/app/family/repository"
	familySvc "github.com/magma-apps/magma-apps-be/internal/app/family/service"
	identityCtr "github.com/magma-apps/magma-apps-be/internal/app/identity/controller"
	identityRepo "github.com/magma-apps/magma-apps-be/internal/app/identity/repository"
	identitySvc "github.com/magma-apps/magma-apps-be/internal/app/identity/service"
	locationCtr "github.com/magma-apps/magma-apps-be/internal/app/location/controller"
	locationRepo "github.com/magma-apps/magma-apps-be/internal/app/location/repository"
	locationSvc "github.com/magma-apps/magma-apps-be/internal/app/location/service"
	safetyCtr "github.com/magma-apps/magma-apps-be/internal/app/safety/controller"
	safetyRepo "github.com/magma-apps/magma-apps-be/internal/app/safety/repository"
	safetySvc "github.com/magma-apps/magma-apps-be/internal/app/safety/service"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
	"github.com/magma-apps/magma-apps-be/internal/infra/env"
	"github.com/magma-apps/magma-apps-be/internal/middlewares"
	"github.com/magma-apps/magma-apps-be/pkg/firebase"
)

func (s *httpServer) MountRoutes(db *sqlx.DB, cfg *env.Env) {
	dbGetter := database.NewDBGetter(db)
	transactor := database.NewTransactor(db)
	var idTokenVerifier contracts.IDTokenVerifier
	if cfg.FirebaseProjectID != "" {
		idTokenVerifier = firebase.NewVerifier(cfg.FirebaseProjectID)
	}
	demoMode := cfg.DemoMode && cfg.AppEnv == "development"
	var demoToken string
	if demoMode {
		demoToken = cfg.DemoMobileToken
	}
	identityService := identitySvc.NewIdentityService(identityRepo.NewIdentityRepository(dbGetter), transactor,
		idTokenVerifier, cfg.MobileJWTSecret, demoToken, demoMode)
	familyService := familySvc.NewFamilyService(familyRepo.NewFamilyRepository(dbGetter))
	locationService := locationSvc.NewLocationService(locationRepo.NewLocationRepository(dbGetter), transactor)
	safetyService := safetySvc.NewSafetyService(safetyRepo.NewSafetyRepository(dbGetter), transactor)
	middleware := middlewares.NewMiddleware(identityService, s.operatorOrigin)
	api := s.app.Group("/api/v1")
	identityCtr.InitIdentityController(api, identityService, middleware, cfg.AppEnv != "development")
	familyCtr.InitFamilyController(api, familyService, middleware)
	locationCtr.InitLocationController(api, locationService, middleware)
	safetyCtr.InitSafetyController(api, safetyService, middleware)
}
