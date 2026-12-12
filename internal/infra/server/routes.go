package server

import (
	"github.com/jmoiron/sqlx"

	"github.com/magma-apps/magma-apps-be/domain/contracts"
	broadcastCtr "github.com/magma-apps/magma-apps-be/internal/app/broadcast/controller"
	broadcastRepo "github.com/magma-apps/magma-apps-be/internal/app/broadcast/repository"
	broadcastSvc "github.com/magma-apps/magma-apps-be/internal/app/broadcast/service"
	familyCtr "github.com/magma-apps/magma-apps-be/internal/app/family/controller"
	familyRepo "github.com/magma-apps/magma-apps-be/internal/app/family/repository"
	familySvc "github.com/magma-apps/magma-apps-be/internal/app/family/service"
	hazardCtr "github.com/magma-apps/magma-apps-be/internal/app/hazard/controller"
	hazardRepo "github.com/magma-apps/magma-apps-be/internal/app/hazard/repository"
	hazardSvc "github.com/magma-apps/magma-apps-be/internal/app/hazard/service"
	identityCtr "github.com/magma-apps/magma-apps-be/internal/app/identity/controller"
	identityRepo "github.com/magma-apps/magma-apps-be/internal/app/identity/repository"
	identitySvc "github.com/magma-apps/magma-apps-be/internal/app/identity/service"
	locationCtr "github.com/magma-apps/magma-apps-be/internal/app/location/controller"
	locationRepo "github.com/magma-apps/magma-apps-be/internal/app/location/repository"
	locationSvc "github.com/magma-apps/magma-apps-be/internal/app/location/service"
	monitoringCtr "github.com/magma-apps/magma-apps-be/internal/app/monitoring/controller"
	monitoringRepo "github.com/magma-apps/magma-apps-be/internal/app/monitoring/repository"
	monitoringSvc "github.com/magma-apps/magma-apps-be/internal/app/monitoring/service"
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
	if demoMode {
		s.mountCommandCenterDemo()
	}
	var demoToken string
	if demoMode {
		demoToken = cfg.DemoMobileToken
	}
	identityService := identitySvc.NewIdentityService(identityRepo.NewIdentityRepository(dbGetter), transactor,
		idTokenVerifier, cfg.MobileJWTSecret, demoToken, demoMode)
	familyService := familySvc.NewFamilyService(familyRepo.NewFamilyRepository(dbGetter))
	locationService := locationSvc.NewLocationService(locationRepo.NewLocationRepository(dbGetter), transactor)
	safetyService := safetySvc.NewSafetyService(safetyRepo.NewSafetyRepository(dbGetter), transactor)
	hazardService := hazardSvc.NewHazardService(hazardRepo.NewHazardRepository(dbGetter), demoMode)
	monitoringService := monitoringSvc.NewMonitoringService(monitoringRepo.NewMonitoringRepository(dbGetter, demoMode), hazardService)
	broadcastService := broadcastSvc.NewBroadcastService(broadcastRepo.NewBroadcastRepository(dbGetter), monitoringService, identityService, transactor, cfg.MobileJWTSecret)
	middleware := middlewares.NewMiddleware(identityService, s.operatorOrigin)
	api := s.app.Group("/api/v1")
	identityCtr.InitIdentityController(api, identityService, middleware, cfg.AppEnv != "development")
	familyCtr.InitFamilyController(api, familyService, middleware)
	locationCtr.InitLocationController(api, locationService, middleware)
	safetyCtr.InitSafetyController(api, safetyService, middleware)
	monitoringCtr.InitMonitoringController(api, monitoringService, middleware)
	hazardCtr.InitHazardController(api, hazardService, middleware)
	broadcastCtr.InitBroadcastController(api, broadcastService, middleware)
}
