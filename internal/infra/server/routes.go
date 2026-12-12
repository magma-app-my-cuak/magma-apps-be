package server

import (
	"github.com/gofiber/fiber/v3"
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

type apiServices struct {
	identity   contracts.IdentityService
	family     contracts.FamilyService
	location   contracts.LocationService
	safety     contracts.SafetyService
	hazard     contracts.HazardService
	monitoring contracts.MonitoringService
	broadcast  contracts.BroadcastService
}

func (s *httpServer) MountRoutes(db *sqlx.DB, cfg *env.Env) {
	demoMode := cfg.DemoMode && cfg.AppEnv == "development"
	if demoMode {
		s.mountCommandCenterDemo()
	}
	svcs := buildAPIServices(db, cfg, demoMode)
	mw := middlewares.NewMiddleware(svcs.identity, s.operatorOrigin)
	registerAPIRoutes(s.app.Group("/api/v1"), svcs, mw, cfg.AppEnv != "development")
}

func buildIDTokenVerifier(projectID string) contracts.IDTokenVerifier {
	if projectID == "" {
		return nil
	}
	return firebase.NewVerifier(projectID)
}

func buildAPIServices(db *sqlx.DB, cfg *env.Env, demoMode bool) apiServices {
	dbGetter := database.NewDBGetter(db)
	transactor := database.NewTransactor(db)
	var demoToken string
	if demoMode {
		demoToken = cfg.DemoMobileToken
	}

	identityService := identitySvc.NewIdentityService(
		identityRepo.NewIdentityRepository(dbGetter),
		transactor,
		buildIDTokenVerifier(cfg.FirebaseProjectID),
		cfg.MobileJWTSecret,
		demoToken,
		demoMode,
	)
	hazardService := hazardSvc.NewHazardService(hazardRepo.NewHazardRepository(dbGetter), demoMode)
	monitoringService := monitoringSvc.NewMonitoringService(
		monitoringRepo.NewMonitoringRepository(dbGetter, demoMode),
		hazardService,
	)

	return apiServices{
		identity:   identityService,
		family:     familySvc.NewFamilyServiceWithTransactor(familyRepo.NewFamilyRepository(dbGetter), transactor),
		location:   locationSvc.NewLocationService(locationRepo.NewLocationRepository(dbGetter), transactor),
		safety:     safetySvc.NewSafetyService(safetyRepo.NewSafetyRepository(dbGetter), transactor),
		hazard:     hazardService,
		monitoring: monitoringService,
		broadcast: broadcastSvc.NewBroadcastService(
			broadcastRepo.NewBroadcastRepository(dbGetter),
			monitoringService,
			identityService,
			transactor,
			cfg.MobileJWTSecret,
		),
	}
}

func registerAPIRoutes(api fiber.Router, svcs apiServices, mw *middlewares.Middleware, secureCookie bool) {
	identityCtr.InitIdentityController(api, svcs.identity, mw, secureCookie)
	familyCtr.InitFamilyController(api, svcs.family, mw)
	locationCtr.InitLocationController(api, svcs.location, mw)
	safetyCtr.InitSafetyController(api, svcs.safety, mw)
	monitoringCtr.InitMonitoringController(api, svcs.monitoring, mw)
	hazardCtr.InitHazardController(api, svcs.hazard, mw)
	broadcastCtr.InitBroadcastController(api, svcs.broadcast, mw)
}
