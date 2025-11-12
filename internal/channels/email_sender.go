package channels

import (
	"context"
	"fmt"
	"log"
	"notifications-service/internal/models"
)

// emailSender is a mock implementation of email notification delivery.
// In MVP, this logs the email content instead of actually sending via SMTP.
// In production, this would integrate with AWS SES, SendGrid, or SMTP server.
type emailSender struct{}

// NewEmailSender creates a new mock email sender.
func NewEmailSender() ChannelSender {
	return &emailSender{}
}

// Send delivers an email notification (mocked).
// Logs the email details instead of actually sending.
func (s *emailSender) Send(ctx context.Context, recipient *models.Recipient, content *models.RenderedContent) error {
	log.Println("════════════════════════════════════════════════════════")
	log.Println("[MOCK EMAIL SENDER] Email Delivery (Simulated)")
	log.Println("════════════════════════════════════════════════════════")
	log.Printf("To:      %s <%s>", recipient.Name, recipient.Email)
	log.Printf("Subject: %s", content.Subject)
	log.Println("────────────────────────────────────────────────────────")
	log.Printf("Body (Plain Text - First 200 chars):")
	if len(content.BodyText) > 200 {
		log.Printf("%s...", content.BodyText[:200])
	} else {
		log.Printf("%s", content.BodyText)
	}
	log.Println("────────────────────────────────────────────────────────")
	log.Println("✅ Email would be sent via SMTP/SES")
	log.Println("   (In production, this would call email provider API)")
	log.Println("════════════════════════════════════════════════════════")
	
	// In MVP, always succeed
	return nil
}

// GetChannelType returns the channel identifier.
func (s *emailSender) GetChannelType() string {
	return models.ChannelEmail
}

// ValidateRecipient checks if recipient has required email information.
func (s *emailSender) ValidateRecipient(recipient *models.Recipient) error {
	if recipient.Email == "" {
		return fmt.Errorf("recipient missing email address")
	}
	return nil
}

// ValidateContent checks if content has required email fields.
func (s *emailSender) ValidateContent(content *models.RenderedContent) error {
	if content.Subject == "" {
		return fmt.Errorf("email missing subject")
	}
	if content.BodyText == "" && content.BodyHTML == "" {
		return fmt.Errorf("email missing body content")
	}
	return nil
}
