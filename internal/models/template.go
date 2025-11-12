package models

// TemplateRenderRequest represents a request to render a template via Template Service API.
type TemplateRenderRequest struct {
	TemplateID string                 `json:"template_id"` // Template identifier
	Channel    string                 `json:"channel"`     // Target channel: "email", "sms", "in-app"
	Locale     string                 `json:"locale"`      // Language/locale (e.g., "en-US")
	Data       map[string]interface{} `json:"data"`        // Dynamic data to fill template placeholders
}

// TemplateRenderResponse represents the response from Template Service API.
type TemplateRenderResponse struct {
	TemplateID      string          `json:"template_id"`
	Channel         string          `json:"channel"`
	Locale          string          `json:"locale"`
	RenderedContent RenderedContent `json:"rendered_content"`
}

// RenderedContent contains the rendered template content for a specific channel.
// Different channels populate different fields.
type RenderedContent struct {
	// Email-specific fields
	Subject  string `json:"subject,omitempty"`   // Email subject line
	BodyHTML string `json:"body_html,omitempty"` // HTML email body
	BodyText string `json:"body_text,omitempty"` // Plain text email body
	
	// In-app-specific fields
	Title      string `json:"title,omitempty"`       // Notification title
	Body       string `json:"body,omitempty"`        // Notification body text
	ActionURL  string `json:"action_url,omitempty"`  // Call-to-action URL
	ActionText string `json:"action_text,omitempty"` // CTA button text
	Icon       string `json:"icon,omitempty"`        // Icon identifier
	Severity   string `json:"severity,omitempty"`    // Visual severity indicator
	
	// SMS uses BodyText field only (character limit)
}

// ToContentMap converts RenderedContent to a map for database storage.
func (rc *RenderedContent) ToContentMap() map[string]interface{} {
	content := make(map[string]interface{})
	
	if rc.Subject != "" {
		content["subject"] = rc.Subject
	}
	if rc.BodyHTML != "" {
		content["body_html"] = rc.BodyHTML
	}
	if rc.BodyText != "" {
		content["body_text"] = rc.BodyText
	}
	if rc.Title != "" {
		content["title"] = rc.Title
	}
	if rc.Body != "" {
		content["body"] = rc.Body
	}
	if rc.ActionURL != "" {
		content["action_url"] = rc.ActionURL
	}
	if rc.ActionText != "" {
		content["action_text"] = rc.ActionText
	}
	if rc.Icon != "" {
		content["icon"] = rc.Icon
	}
	if rc.Severity != "" {
		content["severity"] = rc.Severity
	}
	
	return content
}
