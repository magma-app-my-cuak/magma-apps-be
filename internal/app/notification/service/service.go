package service

import (
	"github.com/magma-apps/magma-apps-be/domain/contracts"
)

type notificationJobService struct {
	repo  contracts.NotificationRepository
	queue contracts.NotificationQueue
	fcm   contracts.FCMSender
}

var _ contracts.NotificationJobService = (*notificationJobService)(nil)

func NewNotificationJobService(
	repo contracts.NotificationRepository,
	queue contracts.NotificationQueue,
	fcm contracts.FCMSender,
) contracts.NotificationJobService {
	return &notificationJobService{
		repo:  repo,
		queue: queue,
		fcm:   fcm,
	}
}
