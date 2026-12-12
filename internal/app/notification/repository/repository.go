package repository

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type notificationRepository struct {
	dbGetter database.DBGetter
}

var _ contracts.NotificationRepository = (*notificationRepository)(nil)

func NewNotificationRepository(dbGetter database.DBGetter) contracts.NotificationRepository {
	return &notificationRepository{dbGetter: dbGetter}
}
