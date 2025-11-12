package channels

import (
	"context"
	"fmt"
	"log"
	"notifications-service/internal/models"
)

// smsSender is a mock implementation of SMS notification delivery.
// In MVP, this logs the SMS content instead of actually sending via Twilio/SNS.
// In production, this would integrate with Twilio, AWS SNS, or similar SMS gateway.
type smsSender struct{}

// NewSMSSender creates a new mock SMS sender.
func NewSMSSender() ChannelSender {
	return &smsSender{}
}

// Send delivers an SMS notification (mocked).
// Logs the SMS details instead of actually sending.
func (s *smsSender) Send(ctx context.Context, recipient *models.Recipient, content *models.RenderedContent) error {
	log.Println("════════════════════════════════════════════════════════")
	log.Println("[MOCK SMS SENDER] SMS Delivery (Simulated)")
	log.Println("════════════════════════════════════════════════════════")
	log.Printf("To:      %s (%s)", recipient.Name, recipient.Phone)
	log.Println("────────────────────────────────────────────────────────")
	log.Printf("Message: %s", content.BodyText)
	log.Printf("Length:  %d characters", len(content.BodyText))
	log.Println("────────────────────────────────────────────────────────")
	log.Println("✅ SMS would be sent via Twilio/SNS")
	log.Println("   (In production, this would call SMS provider API)")
	log.Println("════════════════════════════════════════════════════════")
	
	// In MVP, always succeed
	return nil
}

// GetChannelType returns the channel identifier.
func (s *smsSender) GetChannelType() string {
	return models.ChannelSMS
}

// ValidateRecipient checks if recipient has required phone information.
func (s *smsSender) ValidateRecipient(recipient *models.Recipient) error {
	if recipient.Phone == "" {
		return fmt.Errorf("recipient missing phone number")
	}
	return nil
}

// ValidateContent checks if content has required SMS fields.
func (s *smsSender) ValidateContent(content *models.RenderedContent) error {
	if content.BodyText == "" {
		return fmt.Errorf("SMS missing message body")
	}
	if len(content.BodyText) > 160 {
		log.Printf("[WARNING] SMS message exceeds 160 characters (%d chars), may be split into multiple messages", len(content.BodyText))
	}
	return nil
}
