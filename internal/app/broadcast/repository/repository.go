package repository

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
	"github.com/magma-apps/magma-apps-be/internal/infra/database"
)

type broadcastRepository struct {
	dbGetter database.DBGetter
}

func NewBroadcastRepository(dbGetter database.DBGetter) contracts.BroadcastRepository {
	return &broadcastRepository{dbGetter: dbGetter}
}
