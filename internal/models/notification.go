package models

import "time"

// Notification represents a notification record for a specific user and channel.
// One notification is created per (event, user, channel) combination.
type Notification struct {
	NotificationID string                 `json:"notification_id"` // UUID
	EventID        string                 `json:"event_id"`        // Foreign key to events table
	OrgID          string                 `json:"org_id"`          // Organization identifier
	UserID         string                 `json:"user_id"`         // Recipient user identifier
	Channel        string                 `json:"channel"`         // Delivery channel: "email", "sms", "in-app"
	Status         string                 `json:"status"`          // Current status: "pending", "sent", "failed"
	Priority       int                    `json:"priority"`        // Numeric priority (1=highest, 4=lowest)
	Content        map[string]interface{} `json:"content"`         // Rendered notification content
	CreatedAt      time.Time              `json:"created_at"`      // Creation timestamp
	ProcessedAt    *time.Time             `json:"processed_at"`    // Processing completion timestamp (nullable)
	
	// Retry metadata for failed deliveries
	RetryCount     int        `json:"retry_count"`      // Number of retry attempts made (0 = first attempt)
	LastAttemptAt  *time.Time `json:"last_attempt_at"`  // Timestamp of most recent delivery attempt
	NextRetryAt    *time.Time `json:"next_retry_at"`    // Scheduled time for next retry (exponential backoff)
}

// Channel types supported by the notification system.
const (
	ChannelEmail = "email"
	ChannelSMS   = "sms"
	ChannelInApp = "in-app"
)

// Notification status values.
const (
	StatusPending = "pending" // Notification created, awaiting delivery
	StatusSent    = "sent"    // Successfully delivered
	StatusFailed  = "failed"  // Delivery failed after all attempts
)
