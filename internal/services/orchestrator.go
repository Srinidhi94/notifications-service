package services

import (
	"context"
	"fmt"
	"log"
	"notifications-service/internal/clients"
	"notifications-service/internal/models"
	"notifications-service/internal/repositories"
	
	"golang.org/x/sync/errgroup"
)

// Orchestrator coordinates the complete notification workflow.
// It serves as the main business logic coordinator between all components.
type Orchestrator interface {
	ProcessEvent(ctx context.Context, event *models.Event) error
}

// orchestrator implements Orchestrator interface.
type orchestrator struct {
	eventRepo      repositories.EventRepository
	userClient     clients.UserServiceClient
	templateClient clients.TemplateServiceClient
	routingService *RoutingService
}

// NewOrchestrator creates a new orchestrator instance.
func NewOrchestrator(
	eventRepo repositories.EventRepository,
	userClient clients.UserServiceClient,
	templateClient clients.TemplateServiceClient,
	routingService *RoutingService,
) Orchestrator {
	return &orchestrator{
		eventRepo:      eventRepo,
		userClient:     userClient,
		templateClient: templateClient,
		routingService: routingService,
	}
}

// ProcessEvent orchestrates the complete notification workflow for an event.
// Architecture for per-channel retry:
//  1. Idempotency check - Skip if event already processed
//  2. Validate and store event in database
//  3. Fetch recipients from User Service (cache-first)
//  4. Create ALL notification records with status='pending' (retry-ready)
//  5. Attempt delivery concurrently using errgroup
//  6. Each notification status updated independently (sent/failed)
//  7. Failed notifications marked with retry metadata for future retry worker
func (o *orchestrator) ProcessEvent(ctx context.Context, event *models.Event) error {
	log.Printf("[ORCHESTRATOR] ═══════════════════════════════════════════")
	log.Printf("[ORCHESTRATOR] Processing event: %s", event.EventID)
	log.Printf("[ORCHESTRATOR] Event type: %s, Severity: %s, Org: %s", 
		event.EventType, event.Severity, event.OrgID)
	log.Printf("[ORCHESTRATOR] ═══════════════════════════════════════════")

	// Step 0: Idempotency check - Prevent duplicate processing
	exists, err := o.eventRepo.Exists(ctx, event.EventID)
	if err != nil {
		return fmt.Errorf("failed to check event existence: %w", err)
	}
	if exists {
		log.Printf("[ORCHESTRATOR] ⚠ Event %s already processed (idempotency), skipping", event.EventID)
		return nil // ACK the Kafka message without reprocessing
	}

	// Step 1: Validate event
	if err := event.Validate(); err != nil {
		return fmt.Errorf("event validation failed: %w", err)
	}

	// Step 2: Store event in database (immutable audit log)
	if err := o.eventRepo.Create(ctx, event); err != nil {
		return fmt.Errorf("failed to store event: %w", err)
	}
	log.Printf("[ORCHESTRATOR] ✓ Step 1: Event stored in database")

	// Step 3: Get recipients from User Service (cache-first)
	recipients, err := o.getRecipients(ctx, event)
	if err != nil {
		return fmt.Errorf("failed to get recipients: %w", err)
	}
	log.Printf("[ORCHESTRATOR] ✓ Step 2: Found %d recipients", len(recipients))

	if len(recipients) == 0 {
		log.Printf("[ORCHESTRATOR] ⚠ No recipients found for event, skipping notification")
		return nil
	}

	// Step 4: Prepare all notifications (render templates, create records)
	notifications, err := o.prepareNotifications(ctx, event, recipients)
	if err != nil {
		return fmt.Errorf("failed to prepare notifications: %w", err)
	}
	log.Printf("[ORCHESTRATOR] ✓ Step 3: Prepared %d notifications (status='pending')", len(notifications))

	// Step 5: Deliver all notifications concurrently using errgroup
	g, ctx := errgroup.WithContext(ctx)
	
	for _, notif := range notifications {
		notif := notif // Capture loop variable for goroutine
		g.Go(func() error {
			// Deliver and update status independently per notification
			return o.routingService.DeliverNotification(ctx, notif)
		})
	}

	// Wait for all deliveries to complete (don't fail on partial errors)
	if err := g.Wait(); err != nil {
		log.Printf("[ORCHESTRATOR] ⚠ Some notifications failed (partial delivery): %v", err)
		// Don't return error - partial success is acceptable
	}

	log.Printf("[ORCHESTRATOR] ✓ Step 4: Delivery attempts completed for %d notifications", len(notifications))
	log.Printf("[ORCHESTRATOR] ═══════════════════════════════════════════")
	log.Printf("[ORCHESTRATOR] Event %s processed successfully", event.EventID)
	log.Printf("[ORCHESTRATOR] ═══════════════════════════════════════════")

	return nil
}

// getRecipients fetches the list of users who should receive notifications for this event.
// Combines role-based and user-specific targeting.
func (o *orchestrator) getRecipients(ctx context.Context, event *models.Event) ([]models.User, error) {
	var allRecipients []models.User
	seenUsers := make(map[string]bool) // Deduplicate users

	// Fetch users by roles
	if len(event.Notify.Roles) > 0 {
		users, err := o.userClient.GetUsersByRoles(ctx, event.OrgID, event.Notify.Roles)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch users by roles: %w", err)
		}
		
		for _, user := range users {
			if !seenUsers[user.UserID] {
				allRecipients = append(allRecipients, user)
				seenUsers[user.UserID] = true
			}
		}
	}

	// Fetch specific users by IDs
	if len(event.Notify.Users) > 0 {
		users, err := o.userClient.GetUsersByIDs(ctx, event.OrgID, event.Notify.Users)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch users by IDs: %w", err)
		}
		
		for _, user := range users {
			if !seenUsers[user.UserID] {
				allRecipients = append(allRecipients, user)
				seenUsers[user.UserID] = true
			}
		}
	}

	return allRecipients, nil
}

// renderTemplate calls the Template Service to render content for a specific channel.
func (o *orchestrator) renderTemplate(ctx context.Context, event *models.Event, channel string) (*models.RenderedContent, error) {
	request := &models.TemplateRenderRequest{
		TemplateID: event.TemplateID,
		Channel:    channel,
		Locale:     "en-US", // Default locale, could be user-specific in production
		Data:       event.TemplateData,
	}

	response, err := o.templateClient.RenderTemplate(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("template rendering failed: %w", err)
	}

	return &response.RenderedContent, nil
}

// prepareNotifications creates all notification records with status='pending'.
// This decouples notification creation from delivery, enabling per-channel retry.
// Returns a slice of notification models ready for concurrent delivery.
func (o *orchestrator) prepareNotifications(ctx context.Context, event *models.Event, recipients []models.User) ([]*models.Notification, error) {
	var notifications []*models.Notification

	for _, user := range recipients {
		for _, channel := range user.NotificationPreferences.Channels {
			// Render template for this channel
			content, err := o.renderTemplate(ctx, event, channel)
			if err != nil {
				log.Printf("[ORCHESTRATOR] ✗ Failed to render template for user=%s, channel=%s: %v", user.UserID, channel, err)
				continue // Skip this notification but don't fail entire event
			}

			// Create notification record (will be updated during delivery)
			notification := &models.Notification{
				EventID:   event.EventID,
				OrgID:     event.OrgID,
				UserID:    user.UserID,
				Channel:   channel,
				Priority:  o.calculatePriority(event.Severity),
				Status:    models.StatusPending, // Ready for delivery
				Content: map[string]interface{}{
					"subject":    content.Subject,
					"body":       content.Body,
					"user_name":  user.Name,
					"user_email": user.Email,
				},
			}

			notifications = append(notifications, notification)
		}
	}

	return notifications, nil
}

// calculatePriority maps event severity levels to numeric priority values.
// Priority determines processing order and retry behavior for failed notifications.
// Lower values indicate higher priority (1 = highest, 4 = lowest).
// Returns MEDIUM priority (3) as default for unknown severity levels.
func (o *orchestrator) calculatePriority(severity string) int {
	switch severity {
	case "CRITICAL":
		return 1
	case "HIGH":
		return 2
	case "MEDIUM":
		return 3
	case "LOW":
		return 4
	default:
		return 3
	}
}
