package services

import (
	"context"
	"fmt"
	"log"
	"notifications-service/internal/clients"
	"notifications-service/internal/models"
	"notifications-service/internal/repositories"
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
// Steps:
//  1. Validate and store event in database
//  2. Fetch recipients from User Service (based on roles/users in event)
//  3. For each recipient and each of their preferred channels:
//     - Render template for that channel
//     - Create notification record
//     - Deliver via channel (mocked)
//     - Log delivery attempt
func (o *orchestrator) ProcessEvent(ctx context.Context, event *models.Event) error {
	log.Printf("[ORCHESTRATOR] ═══════════════════════════════════════════")
	log.Printf("[ORCHESTRATOR] Processing event: %s", event.EventID)
	log.Printf("[ORCHESTRATOR] Event type: %s, Severity: %s, Org: %s", 
		event.EventType, event.Severity, event.OrgID)
	log.Printf("[ORCHESTRATOR] ═══════════════════════════════════════════")

	// Step 1: Validate event
	if err := event.Validate(); err != nil {
		return fmt.Errorf("event validation failed: %w", err)
	}

	// Step 2: Store event in database (immutable audit log)
	if err := o.eventRepo.Create(ctx, event); err != nil {
		return fmt.Errorf("failed to store event: %w", err)
	}
	log.Printf("[ORCHESTRATOR] ✓ Step 1: Event stored in database")

	// Step 3: Get recipients from User Service
	recipients, err := o.getRecipients(ctx, event)
	if err != nil {
		return fmt.Errorf("failed to get recipients: %w", err)
	}
	log.Printf("[ORCHESTRATOR] ✓ Step 2: Found %d recipients", len(recipients))

	if len(recipients) == 0 {
		log.Printf("[ORCHESTRATOR] ⚠ No recipients found for event, skipping notification")
		return nil
	}

	// Step 4: Process notifications for each recipient and each channel
	totalNotifications := 0
	for _, user := range recipients {
		for _, channel := range user.NotificationPreferences.Channels {
			totalNotifications++
			
			log.Printf("[ORCHESTRATOR] Processing notification %d: User=%s, Channel=%s", 
				totalNotifications, user.Name, channel)
			
			// Render template for this channel
			content, err := o.renderTemplate(ctx, event, channel)
			if err != nil {
				log.Printf("[ORCHESTRATOR] ✗ Failed to render template for channel %s: %v", channel, err)
				continue
			}

			// Route notification (create record, send, log)
			if err := o.routingService.RouteNotification(ctx, event, &user, channel, content); err != nil {
				log.Printf("[ORCHESTRATOR] ✗ Failed to route notification: %v", err)
				continue
			}
		}
	}

	log.Printf("[ORCHESTRATOR] ✓ Step 3: Created and sent %d notifications", totalNotifications)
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
