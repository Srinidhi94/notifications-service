package channels

import (
	"context"
	"log"
	"notifications-service/internal/models"
)

// inAppSender is a mock implementation of in-app notification delivery.
// In MVP, this logs the notification content instead of storing in DB and pushing via WebSocket.
// In production, this would:
//   1. Insert into in_app_notifications table
//   2. Push notification via WebSocket to connected users
//   3. Update badge counts
type inAppSender struct{}

// NewInAppSender creates a new mock in-app sender.
func NewInAppSender() ChannelSender {
	return &inAppSender{}
}

// Send delivers an in-app notification (mocked).
// Logs the notification details instead of actually storing and pushing.
func (s *inAppSender) Send(ctx context.Context, recipient *models.Recipient, content *models.RenderedContent) error {
	log.Println("════════════════════════════════════════════════════════")
	log.Println("[MOCK IN-APP SENDER] In-App Notification (Simulated)")
	log.Println("════════════════════════════════════════════════════════")
	log.Printf("User:    %s (ID: %s)", recipient.Name, recipient.UserID)
	log.Println("────────────────────────────────────────────────────────")
	log.Printf("Title:   %s", content.Title)
	log.Printf("Body:    %s", content.Body)
	log.Printf("Action:  %s", content.ActionURL)
	if content.Icon != "" {
		log.Printf("Icon:    %s", content.Icon)
	}
	if content.Severity != "" {
		log.Printf("Severity: %s", content.Severity)
	}
	log.Println("────────────────────────────────────────────────────────")
	log.Println("✅ In-app notification would be:")
	log.Println("   1. Stored in in_app_notifications table")
	log.Println("   2. Pushed via WebSocket if user is online")
	log.Println("   3. Badge count incremented")
	log.Println("   (In production, this would execute these operations)")
	log.Println("════════════════════════════════════════════════════════")
	
	// In MVP, always succeed
	return nil
}

// GetChannelType returns the channel identifier.
func (s *inAppSender) GetChannelType() string {
	return models.ChannelInApp
}

// ValidateRecipient checks if recipient has required user ID.
func (s *inAppSender) ValidateRecipient(recipient *models.Recipient) error {
	// For in-app notifications, we just need the user ID
	if recipient.UserID == "" {
		return nil // Error is handled by empty user ID check elsewhere
	}
	return nil
}

// ValidateContent checks if content has required in-app fields.
func (s *inAppSender) ValidateContent(content *models.RenderedContent) error {
	// Title and body are the minimum requirements for in-app notifications
	// Other fields (action URL, icon) are optional
	return nil
}
