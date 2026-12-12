package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/rs/zerolog/log"

	"github.com/magma-apps/magma-apps-be/domain/dto"
	"github.com/magma-apps/magma-apps-be/domain/entity"
	"github.com/magma-apps/magma-apps-be/domain/errx"
)

const (
	outboxClaimLimit          = 20
	publishLeaseDuration      = 30 * time.Second
	publishErrorLeaseDuration = 15 * time.Second
	deliveryLeaseDuration     = 60 * time.Second
	baseRetryBackoff          = 30 * time.Second
	maxRetryBackoff           = 15 * time.Minute
	maxSanitizedErrorLen      = 300

	channelFamilySOS   = "cuak_family_sos"
	channelHazardAlert = "cuak_hazard_alert"
	channelGeneralInfo = "cuak_general_info"

	defaultHazardRadiusMeters  = 150_000.0
	extendedHazardRadiusMeters = 250_000.0
)

type retryableError interface {
	IsRetryable() bool
}

func (s *notificationJobService) PublishOutbox(ctx context.Context) error {
	events, err := s.repo.ClaimOutboxEvents(ctx, outboxClaimLimit, publishLeaseDuration)
	if err != nil {
		return err
	}
	var relayErrors error
	for _, event := range events {
		enqueueErr := s.queue.EnqueueSendNotification(ctx, event.ID, dto.SendNotificationJob{OutboxID: event.ID})
		if enqueueErr == nil {
			if markErr := s.repo.MarkOutboxPublished(ctx, event.ID); markErr != nil {
				relayErrors = errors.Join(relayErrors, markErr)
			}
			continue
		}
		_ = s.repo.RecordOutboxFailure(
			ctx,
			event.ID,
			sanitizeErrorMessage(enqueueErr),
			time.Now().UTC().Add(publishErrorLeaseDuration),
		)
		relayErrors = errors.Join(relayErrors, enqueueErr)
	}
	return relayErrors
}

func (s *notificationJobService) ProcessOutboxEvent(ctx context.Context, outboxID uuid.UUID) error {
	if outboxID == uuid.Nil {
		return errx.Invalid("outbox_id is required")
	}

	event, err := s.repo.ClaimOutboxForDelivery(ctx, outboxID, deliveryLeaseDuration)
	if err != nil {
		return err
	}
	if event.ID == uuid.Nil {
		return nil
	}

	if s.fcm == nil || !s.fcm.Enabled() {
		if err := s.repo.MarkOutboxCompleted(ctx, event.ID); err != nil {
			return err
		}
		logDeliverySummary(event, 0, 0, 0, 0, 0, true)
		return nil
	}

	targets, template, err := s.resolveTargetsAndTemplate(ctx, event)
	if err != nil {
		var invErr errx.Invalid
		if errors.As(err, &invErr) {
			_ = s.repo.RecordOutboxFailure(ctx, event.ID, truncateString(invErr.Error(), maxSanitizedErrorLen), time.Now().UTC().Add(maxRetryBackoff))
			return err
		}
		backoff := retryBackoff(ctx)
		_ = s.repo.RecordOutboxFailure(ctx, event.ID, sanitizeErrorMessage(err), time.Now().UTC().Add(backoff))
		return err
	}

	var sentCount, deletedCount, permanentFailedCount, retryableFailedCount int
	var retryableReasons []string

	for _, target := range targets {
		msg := dto.PushMessage{
			Token:     target.FCMToken,
			Title:     template.Title,
			Body:      template.Body,
			Data:      maps.Clone(template.Data),
			ChannelID: template.ChannelID,
		}
		sendErr := s.fcm.Send(ctx, msg)
		if sendErr == nil {
			sentCount++
			continue
		}
		if errors.Is(sendErr, errx.FCMTokenUnregistered) {
			if delErr := s.repo.DeleteUserDeviceByID(ctx, target.ID); delErr != nil {
				retryableFailedCount++
				retryableReasons = append(retryableReasons, sanitizeErrorMessage(delErr))
				continue
			}
			deletedCount++
			continue
		}
		if isRetryableError(sendErr) {
			retryableFailedCount++
			retryableReasons = append(retryableReasons, sanitizeErrorMessage(sendErr))
			continue
		}
		permanentFailedCount++
	}

	logDeliverySummary(event, len(targets), sentCount, deletedCount, permanentFailedCount, retryableFailedCount, false)

	if len(retryableReasons) > 0 {
		summary := truncateString(strings.Join(retryableReasons, "; "), maxSanitizedErrorLen)
		_ = s.repo.RecordOutboxFailure(ctx, event.ID, summary, time.Now().UTC().Add(retryBackoff(ctx)))
		return errors.New(summary)
	}

	return s.repo.MarkOutboxCompleted(ctx, event.ID)
}

func (s *notificationJobService) resolveTargetsAndTemplate(ctx context.Context, event entity.NotificationOutboxEvent) ([]entity.UserDeviceTarget, dto.PushMessage, error) {
	switch event.EventType {
	case "sos_started":
		var payload dto.SOSStartedOutboxPayload
		if err := json.Unmarshal([]byte(event.PayloadJSON), &payload); err != nil || payload.FamilyID == uuid.Nil || payload.SOSID == uuid.Nil {
			return nil, dto.PushMessage{}, errx.Invalid("malformed sos_started outbox payload")
		}
		targets, err := s.repo.ListFamilyDeviceTargets(ctx, payload.FamilyID, payload.ActorUserID, nil)
		if err != nil {
			return nil, dto.PushMessage{}, err
		}
		title := "DARURAT SOS KELUARGA"
		body := fmt.Sprintf("%s mengaktifkan SOS di %s", fallbackName(payload.ActorName, "Anggota keluarga"), fallbackName(payload.FamilyName, "Keluarga"))
		return targets, dto.PushMessage{
			Title:     title,
			Body:      body,
			ChannelID: channelFamilySOS,
			Data: map[string]string{
				"event_type": "sos_started",
				"sos_id":     payload.SOSID.String(),
				"family_id":  payload.FamilyID.String(),
				"title":      title,
				"body":       body,
			},
		}, nil

	case "family_ping":
		var payload dto.FamilyPingOutboxPayload
		if err := json.Unmarshal([]byte(event.PayloadJSON), &payload); err != nil || payload.FamilyID == uuid.Nil || payload.PingID == uuid.Nil {
			return nil, dto.PushMessage{}, errx.Invalid("malformed family_ping outbox payload")
		}
		targets, err := s.repo.ListFamilyDeviceTargets(ctx, payload.FamilyID, payload.ActorUserID, payload.TargetUserID)
		if err != nil {
			return nil, dto.PushMessage{}, err
		}
		actorName := fallbackName(payload.ActorName, "Anggota keluarga")
		familyName := fallbackName(payload.FamilyName, "Keluarga")
		title := fmt.Sprintf("Ping dari %s", actorName)
		body := strings.TrimSpace(payload.Message)
		if body == "" {
			body = fmt.Sprintf("%s mengirim ping keluarga di %s", actorName, familyName)
		}
		return targets, dto.PushMessage{
			Title:     title,
			Body:      body,
			ChannelID: channelGeneralInfo,
			Data: map[string]string{
				"event_type": "family_ping",
				"ping_id":    payload.PingID.String(),
				"family_id":  payload.FamilyID.String(),
				"title":      title,
				"body":       body,
			},
		}, nil

	case "magma_hazard":
		var payload dto.MagmaHazardOutboxPayload
		if err := json.Unmarshal([]byte(event.PayloadJSON), &payload); err != nil || strings.TrimSpace(payload.HazardType) == "" || strings.TrimSpace(payload.SourceID) == "" {
			return nil, dto.PushMessage{}, errx.Invalid("malformed magma_hazard outbox payload")
		}
		sev := strings.ToLower(strings.TrimSpace(payload.Severity))
		broadcastAll := payload.Lat == nil || payload.Lng == nil || sev == "tsunami" || sev == "tsunami_warning"
		radius := hazardRadiusMeters(payload.Severity)
		targets, err := s.repo.ListHazardDeviceTargets(ctx, payload.Lat, payload.Lng, radius, broadcastAll)
		if err != nil {
			return nil, dto.PushMessage{}, err
		}
		title := hazardNotificationTitle(payload.HazardType, payload.Severity)
		body := hazardNotificationBody(payload.Title, payload.Severity)
		data := map[string]string{
			"event_type":  "magma_hazard",
			"hazard_type": payload.HazardType,
			"source_id":   payload.SourceID,
			"title":       title,
			"body":        body,
		}
		if payload.Lat != nil && payload.Lng != nil {
			data["lat"] = strconv.FormatFloat(*payload.Lat, 'f', -1, 64)
			data["lng"] = strconv.FormatFloat(*payload.Lng, 'f', -1, 64)
		}
		return targets, dto.PushMessage{
			Title:     title,
			Body:      body,
			ChannelID: channelHazardAlert,
			Data:      data,
		}, nil

	default:
		return nil, dto.PushMessage{}, errx.Invalid("unsupported notification outbox event type")
	}
}

func hazardRadiusMeters(severity string) float64 {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "awas", "high", "tsunami", "tsunami_warning":
		return extendedHazardRadiusMeters
	default:
		return defaultHazardRadiusMeters
	}
}

func hazardNotificationTitle(hazardType, severity string) string {
	sev := strings.ToLower(strings.TrimSpace(severity))
	if sev == "tsunami" || sev == "tsunami_warning" {
		return "Peringatan Gempa & Potensi Tsunami"
	}
	switch strings.ToLower(strings.TrimSpace(hazardType)) {
	case "volcano":
		return "Peringatan Aktivitas Gunung Api"
	case "earthquake":
		return "Peringatan Gempa Bumi"
	case "ground_movement":
		return "Peringatan Gerakan Tanah"
	default:
		return "Peringatan Bencana MAGMA"
	}
}

func hazardNotificationBody(title, severity string) string {
	cleanTitle := fallbackName(title, "Pembaruan aktivitas bencana MAGMA")
	cleanSeverity := strings.TrimSpace(severity)
	if cleanSeverity == "" {
		return cleanTitle
	}
	return fmt.Sprintf("%s (%s)", cleanTitle, strings.ToUpper(cleanSeverity))
}

func fallbackName(value, fallback string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fallback
	}
	return trimmed
}

func isRetryableError(err error) bool {
	var r retryableError
	return errors.As(err, &r) && r.IsRetryable()
}

func retryBackoff(ctx context.Context) time.Duration {
	retryCount, ok := asynq.GetRetryCount(ctx)
	if !ok || retryCount < 0 {
		retryCount = 0
	}
	if retryCount > 5 {
		retryCount = 5
	}
	backoff := baseRetryBackoff << retryCount
	if backoff > maxRetryBackoff {
		return maxRetryBackoff
	}
	return backoff
}

func sanitizeErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	return truncateString(err.Error(), maxSanitizedErrorLen)
}

func truncateString(s string, maxLen int) string {
	valid := strings.ToValidUTF8(s, "")
	if maxLen <= 0 || utf8.RuneCountInString(valid) <= maxLen {
		return valid
	}
	runes := []rune(valid)
	return string(runes[:maxLen])
}

func logDeliverySummary(event entity.NotificationOutboxEvent, targetCount, sentCount, deletedCount, permanentFailedCount, retryableFailedCount int, noop bool) {
	evt := log.Info().
		Str("outbox_id", event.ID.String()).
		Str("event_type", event.EventType).
		Bool("fcm_noop", noop).
		Int("target_count", targetCount).
		Int("sent_count", sentCount).
		Int("deleted_unregistered_count", deletedCount).
		Int("permanent_failed_count", permanentFailedCount).
		Int("retryable_failed_count", retryableFailedCount)
	if event.FamilyID != nil {
		evt = evt.Str("family_id", event.FamilyID.String())
	}
	evt.Msg("[Notification] Processed outbox event")
}
