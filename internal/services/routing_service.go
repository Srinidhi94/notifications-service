package services

import (
	"context"
	"fmt"
	"log"
	"notifications-service/internal/channels"
	"notifications-service/internal/models"
	"notifications-service/internal/repositories"
	"time"

	"github.com/google/uuid"
)

// RoutingService handles notification creation, channel delivery, and delivery logging.
type RoutingService struct {
	notificationRepo repositories.NotificationRepository
	deliveryLogRepo  repositories.DeliveryLogRepository
	channelRegistry  channels.ChannelRegistry
}

// NewRoutingService creates a new routing service instance.
func NewRoutingService(
	notificationRepo repositories.NotificationRepository,
	deliveryLogRepo repositories.DeliveryLogRepository,
	channelRegistry channels.ChannelRegistry,
) *RoutingService {
	return &RoutingService{
		notificationRepo: notificationRepo,
		deliveryLogRepo:  deliveryLogRepo,
		channelRegistry:  channelRegistry,
	}
}

// DeliverNotification handles delivery of a pre-created notification.
// Architecture for per-channel retry:
//  1. Creates notification record in DB with status='pending'
//  2. Attempts delivery via channel
//  3. Updates status to 'sent' or 'failed' independently
//  4. Sets retry metadata if delivery fails
//  5. Each notification can be retried independently in the future
func (s *RoutingService) DeliverNotification(ctx context.Context, notification *models.Notification) error {
	// Generate unique notification ID
	notification.NotificationID = uuid.New().String()
	notification.CreatedAt = time.Now()
	notification.RetryCount = 0 // First attempt

	// Step 1: Create notification record with status='pending'
	if err := s.notificationRepo.Create(ctx, notification); err != nil {
		return fmt.Errorf("failed to create notification record: %w", err)
	}

	log.Printf("[ROUTING] Created notification record: ID=%s, User=%s, Channel=%s", 
		notification.NotificationID, notification.UserID, notification.Channel)

	// Step 2: Get channel sender
	sender := s.channelRegistry.GetSender(notification.Channel)
	if sender == nil {
		// Channel not supported - mark as failed with retry info
		now := time.Now()
		nextRetry := now.Add(1 * time.Minute)
		s.notificationRepo.UpdateRetryInfo(ctx, notification.NotificationID, 0, &now, &nextRetry)
		
		return s.logDeliveryFailure(
			ctx,
			notification.NotificationID,
			fmt.Sprintf("Channel not supported: %s", notification.Channel),
		)
	}

	// Step 3: Attempt delivery via channel (mocked in MVP)
	recipient := &models.Recipient{
		UserID: notification.UserID,
		// Extract from content for display
		Name:  fmt.Sprintf("%v", notification.Content["user_name"]),
		Email: fmt.Sprintf("%v", notification.Content["user_email"]),
	}
	
	renderedContent := &models.RenderedContent{
		Subject: fmt.Sprintf("%v", notification.Content["subject"]),
		Body:    fmt.Sprintf("%v", notification.Content["body"]),
	}

	err := sender.Send(ctx, recipient, renderedContent)

	// Step 4: Update status and retry metadata based on delivery outcome
	now := time.Now()
	if err != nil {
		// Delivery failed - mark for retry
		nextRetry := now.Add(1 * time.Minute) // Exponential backoff: 1min, 2min, 4min...
		s.notificationRepo.UpdateRetryInfo(ctx, notification.NotificationID, 0, &now, &nextRetry)
		
		return s.logDeliveryFailure(
			ctx,
			notification.NotificationID,
			fmt.Sprintf("Channel delivery failed: %v", err),
		)
	}

	// Delivery succeeded
	s.notificationRepo.UpdateRetryInfo(ctx, notification.NotificationID, 0, &now, nil)
	return s.logDeliverySuccess(ctx, notification.NotificationID, notification.Channel, recipient)
}

// RouteNotification handles the complete notification routing workflow:
// 1. Creates notification record in database
// 2. Sends notification via appropriate channel
// 3. Logs delivery attempt
// 4. Updates notification status
// NOTE: This method is kept for backward compatibility. New code should use DeliverNotification.
func (s *RoutingService) RouteNotification(
	ctx context.Context,
	event *models.Event,
	user *models.User,
	channel string,
	content *models.RenderedContent,
) error {
	// Step 1: Create notification record
	notification := &models.Notification{
		NotificationID: uuid.New().String(),
		EventID:        event.EventID,
		OrgID:          event.OrgID,
		UserID:         user.UserID,
		Channel:        channel,
		Status:         models.StatusPending,
		Priority:       event.GetPriority(),
		Content:        content.ToContentMap(),
		CreatedAt:      time.Now(),
	}

	if err := s.notificationRepo.Create(ctx, notification); err != nil {
		return fmt.Errorf("failed to create notification record: %w", err)
	}

	log.Printf("[ROUTING] Created notification record: ID=%s, Channel=%s", 
		notification.NotificationID, channel)

	// Step 2: Get channel sender
	sender := s.channelRegistry.GetSender(channel)
	if sender == nil {
		return s.logDeliveryFailure(
			ctx,
			notification.NotificationID,
			fmt.Sprintf("Channel not supported: %s", channel),
		)
	}

	// Step 3: Send notification via channel (mocked in MVP)
	recipient := user.ToRecipient()
	err := sender.Send(ctx, &recipient, content)

	// Step 4: Log delivery attempt
	if err != nil {
		// Delivery failed
		return s.logDeliveryFailure(
			ctx,
			notification.NotificationID,
			fmt.Sprintf("Channel delivery failed: %v", err),
		)
	}

	// Delivery succeeded
	return s.logDeliverySuccess(ctx, notification.NotificationID, channel, &recipient)
}

// logDeliverySuccess logs a successful delivery attempt and updates notification status.
func (s *RoutingService) logDeliverySuccess(
	ctx context.Context,
	notificationID string,
	channel string,
	recipient *models.Recipient,
) error {
	// Create delivery log entry
	deliveryLog := &models.DeliveryLog{
		LogID:          uuid.New().String(),
		NotificationID: notificationID,
		AttemptNumber:  1, // MVP: Single attempt only
		Status:         models.DeliveryStatusSuccess,
		Message:        formatSuccessMessage(channel, recipient),
		AttemptedAt:    time.Now(),
	}

	if err := s.deliveryLogRepo.Create(ctx, deliveryLog); err != nil {
		return fmt.Errorf("failed to log delivery: %w", err)
	}

	// Update notification status
	if err := s.notificationRepo.UpdateStatus(ctx, notificationID, models.StatusSent); err != nil {
		return fmt.Errorf("failed to update notification status: %w", err)
	}

	log.Printf("[ROUTING] ✓ Delivery logged as successful: NotificationID=%s", notificationID)
	return nil
}

// logDeliveryFailure logs a failed delivery attempt and updates notification status.
func (s *RoutingService) logDeliveryFailure(
	ctx context.Context,
	notificationID string,
	errorMessage string,
) error {
	// Create delivery log entry
	deliveryLog := &models.DeliveryLog{
		LogID:          uuid.New().String(),
		NotificationID: notificationID,
		AttemptNumber:  1, // MVP: Single attempt only
		Status:         models.DeliveryStatusFailed,
		Message:        errorMessage,
		AttemptedAt:    time.Now(),
	}

	if err := s.deliveryLogRepo.Create(ctx, deliveryLog); err != nil {
		return fmt.Errorf("failed to log delivery failure: %w", err)
	}

	// Update notification status
	if err := s.notificationRepo.UpdateStatus(ctx, notificationID, models.StatusFailed); err != nil {
		return fmt.Errorf("failed to update notification status: %w", err)
	}

	log.Printf("[ROUTING] ✗ Delivery logged as failed: NotificationID=%s, Error=%s", 
		notificationID, errorMessage)
	return fmt.Errorf("delivery failed: %s", errorMessage)
}

// formatSuccessMessage creates a descriptive success message for delivery logs.
func formatSuccessMessage(channel string, recipient *models.Recipient) string {
	switch channel {
	case models.ChannelEmail:
		return fmt.Sprintf("[MOCK] Email sent to %s (%s)", recipient.Name, recipient.Email)
	case models.ChannelSMS:
		return fmt.Sprintf("[MOCK] SMS sent to %s (%s)", recipient.Name, recipient.Phone)
	case models.ChannelInApp:
		return fmt.Sprintf("[MOCK] In-app notification created for %s (UserID: %s)", 
			recipient.Name, recipient.UserID)
	default:
		return fmt.Sprintf("[MOCK] Notification sent via %s", channel)
	}
}
