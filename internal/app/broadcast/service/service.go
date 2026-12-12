package service

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type broadcastService struct {
	broadcastRepo     contracts.BroadcastRepository
	monitoringService contracts.MonitoringService
	identityService   contracts.IdentityService
	transactor        database.Transactor
	selector          recipientSelector
}

func NewBroadcastService(broadcastRepo contracts.BroadcastRepository, monitoringService contracts.MonitoringService,
	identityService contracts.IdentityService, transactor database.Transactor, secret string) contracts.BroadcastService {
	return &broadcastService{broadcastRepo: broadcastRepo, monitoringService: monitoringService,
		identityService: identityService, transactor: transactor, selector: newRecipientSelector(secret)}
}
