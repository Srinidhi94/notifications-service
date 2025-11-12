package clients

import (
	"context"
	"fmt"
	"log"
	"notifications-service/internal/models"
	"strings"
	"time"
)

// TemplateServiceClient defines the interface for interacting with the Template Service API.
// In MVP, this is mocked. In production, this would make actual HTTP calls.
type TemplateServiceClient interface {
	RenderTemplate(ctx context.Context, req *models.TemplateRenderRequest) (*models.TemplateRenderResponse, error)
}

// mockTemplateServiceClient is a mock implementation of TemplateServiceClient for MVP testing.
// Returns hardcoded template content to simulate API responses.
type mockTemplateServiceClient struct{}

// NewMockTemplateServiceClient creates a new mock Template Service client.
func NewMockTemplateServiceClient() TemplateServiceClient {
	return &mockTemplateServiceClient{}
}

// RenderTemplate renders a template with the provided data.
// Mock implementation generates template content based on channel type.
func (c *mockTemplateServiceClient) RenderTemplate(ctx context.Context, req *models.TemplateRenderRequest) (*models.TemplateRenderResponse, error) {
	// Simulate API latency
	time.Sleep(30 * time.Millisecond)
	
	log.Printf("[MOCK TEMPLATE SERVICE] POST /templates/%s/render (channel=%s)", req.TemplateID, req.Channel)
	
	// Generate rendered content based on channel
	var content models.RenderedContent
	
	switch req.Channel {
	case models.ChannelEmail:
		content = c.renderEmailTemplate(req)
	case models.ChannelSMS:
		content = c.renderSMSTemplate(req)
	case models.ChannelInApp:
		content = c.renderInAppTemplate(req)
	default:
		return nil, fmt.Errorf("unsupported channel: %s", req.Channel)
	}
	
	response := &models.TemplateRenderResponse{
		TemplateID:      req.TemplateID,
		Channel:         req.Channel,
		Locale:          req.Locale,
		RenderedContent: content,
	}
	
	log.Printf("[MOCK TEMPLATE SERVICE] Template rendered successfully")
	return response, nil
}

// renderEmailTemplate generates mock email content.
func (c *mockTemplateServiceClient) renderEmailTemplate(req *models.TemplateRenderRequest) models.RenderedContent {
	// Extract common fields from template data
	userName := getStringValue(req.Data, "user_name", "User")
	eventType := inferEventTypeFromTemplate(req.TemplateID)
	
	// Generate subject
	subject := fmt.Sprintf("🚨 %s", formatTitle(eventType))
	
	// Generate HTML body
	bodyHTML := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head>
	<meta charset="UTF-8">
	<style>
		body { font-family: Arial, sans-serif; line-height: 1.6; color: #333; }
		.header { background: #f4f4f4; padding: 20px; text-align: center; }
		.content { padding: 20px; }
		.alert { background: #fff3cd; border-left: 4px solid #ffc107; padding: 15px; margin: 20px 0; }
		.button { display: inline-block; padding: 10px 20px; background: #007bff; color: #fff; text-decoration: none; border-radius: 4px; }
	</style>
</head>
<body>
	<div class="header">
		<h2>WideField Security Alert</h2>
	</div>
	<div class="content">
		<h3>%s</h3>
		<div class="alert">
			<p>Hello %s,</p>
			<p>We've detected an event that requires your attention.</p>
			%s
		</div>
		<p>
			<a href="https://app.widefield.com/alerts" class="button">View Details</a>
		</p>
		<p style="color: #666; font-size: 12px;">This is an automated notification from WideField IAM Monitoring.</p>
	</div>
</body>
</html>
	`, formatTitle(eventType), userName, formatTemplateDataAsHTML(req.Data))
	
	// Generate plain text body
	bodyText := fmt.Sprintf(`%s

Hello %s,

We've detected an event that requires your attention.

%s

View details at: https://app.widefield.com/alerts

---
This is an automated notification from WideField IAM Monitoring.
	`, formatTitle(eventType), userName, formatTemplateDataAsText(req.Data))
	
	return models.RenderedContent{
		Subject:  subject,
		BodyHTML: bodyHTML,
		BodyText: bodyText,
	}
}

// renderSMSTemplate generates mock SMS content.
func (c *mockTemplateServiceClient) renderSMSTemplate(req *models.TemplateRenderRequest) models.RenderedContent {
	eventType := inferEventTypeFromTemplate(req.TemplateID)
	message := fmt.Sprintf("ALERT: %s. Check WideField app immediately.", formatTitle(eventType))
	
	// SMS has character limits
	if len(message) > 160 {
		message = message[:157] + "..."
	}
	
	return models.RenderedContent{
		BodyText: message,
	}
}

// renderInAppTemplate generates mock in-app notification content.
func (c *mockTemplateServiceClient) renderInAppTemplate(req *models.TemplateRenderRequest) models.RenderedContent {
	eventType := inferEventTypeFromTemplate(req.TemplateID)
	userName := getStringValue(req.Data, "user_name", "User")
	
	title := formatTitle(eventType)
	body := fmt.Sprintf("Hello %s, we've detected activity that requires your attention.", userName)
	
	return models.RenderedContent{
		Title:      title,
		Body:       body,
		ActionURL:  "/alerts",
		ActionText: "View Details",
		Icon:       "alert-circle",
		Severity:   "high",
	}
}

// Helper functions

func inferEventTypeFromTemplate(templateID string) string {
	// Parse template ID to infer event type
	// e.g., "tmpl-session-hijack" -> "Session Hijacking"
	parts := strings.Split(templateID, "-")
	if len(parts) > 1 {
		return strings.Join(parts[1:], " ")
	}
	return "Security Event"
}

func formatTitle(s string) string {
	return strings.Title(strings.ReplaceAll(s, "_", " "))
}

func getStringValue(data map[string]interface{}, key, defaultValue string) string {
	if val, ok := data[key]; ok {
		if strVal, ok := val.(string); ok {
			return strVal
		}
	}
	return defaultValue
}

func formatTemplateDataAsHTML(data map[string]interface{}) string {
	var html strings.Builder
	html.WriteString("<ul>")
	for key, value := range data {
		html.WriteString(fmt.Sprintf("<li><strong>%s:</strong> %v</li>", formatTitle(key), value))
	}
	html.WriteString("</ul>")
	return html.String()
}

func formatTemplateDataAsText(data map[string]interface{}) string {
	var text strings.Builder
	for key, value := range data {
		text.WriteString(fmt.Sprintf("- %s: %v\n", formatTitle(key), value))
	}
	return text.String()
}
