package queue

const (
	TypeScheduledCheckDependencies    = "scheduled:check_dependencies"
	TypeScheduledCleanupLocations     = "scheduled:cleanup_locations"
	TypeScheduledSyncVolcanoes        = "scheduled:sync_volcanoes"
	TypeScheduledSyncEarthquakes      = "scheduled:sync_earthquakes"
	TypeScheduledSyncGroundMovements  = "scheduled:sync_ground_movements"
	TypeScheduledPublishOutbox        = "scheduled:publish_outbox"
	TypeBroadcastSendBatch            = "broadcast:send_batch"
	TypeScheduledPublishNotifications = "scheduled:publish_notifications"
	TypeNotificationSendFCM           = "notification:send_fcm"
)
