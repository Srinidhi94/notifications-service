package models

import "time"

// Event represents a notification event received from Kafka.
// This structure matches the contract defined by producer services (Rules Engine, User Service, etc.).
type Event struct {
	EventID       string                 `json:"event_id"`
	EventType     string                 `json:"event_type"`
	OrgID         string                 `json:"org_id"`
	Severity      string                 `json:"severity"`
	TemplateID    string                 `json:"template_id"`
	Notify        NotifyTargets          `json:"notify"`
	TemplateData  map[string]interface{} `json:"template_data"`
	Timestamp     time.Time              `json:"timestamp"`
	SourceService string                 `json:"source_service"`
	Metadata      map[string]interface{} `json:"metadata,omitempty"`
}

// NotifyTargets specifies who should receive notifications for this event.
// Either Roles or Users (or both) must be provided.
type NotifyTargets struct {
	Roles []string `json:"roles,omitempty"` // Role-based targeting (e.g., "admin", "security_officer")
	Users []string `json:"users,omitempty"` // User-specific targeting (user IDs)
}

// Severity levels define the urgency of notifications.
const (
	SeverityCritical = "CRITICAL" // Immediate delivery, bypasses user preferences
	SeverityHigh     = "HIGH"     // Fast delivery, minimal preference checks
	SeverityMedium   = "MEDIUM"   // Standard delivery, respects all preferences
	SeverityLow      = "LOW"      // Digest-eligible, respects all preferences
)

// Validate checks if the event has all required fields and valid values.
func (e *Event) Validate() error {
	if e.EventID == "" {
		return ErrMissingEventID
	}
	if e.EventType == "" {
		return ErrMissingEventType
	}
	if e.OrgID == "" {
		return ErrMissingOrgID
	}
	if !isValidSeverity(e.Severity) {
		return ErrInvalidSeverity
	}
	if e.TemplateID == "" {
		return ErrMissingTemplateID
	}
	if len(e.Notify.Roles) == 0 && len(e.Notify.Users) == 0 {
		return ErrMissingNotifyTargets
	}
	return nil
}

// isValidSeverity checks if the severity level is one of the defined constants.
func isValidSeverity(severity string) bool {
	switch severity {
	case SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow:
		return true
	default:
		return false
	}
}

// GetPriority converts severity to numeric priority for database storage.
// Lower number = higher priority.
func (e *Event) GetPriority() int {
	switch e.Severity {
	case SeverityCritical:
		return 1
	case SeverityHigh:
		return 2
	case SeverityMedium:
		return 3
	case SeverityLow:
		return 4
	default:
		return 3 // Default to medium
	}
}
