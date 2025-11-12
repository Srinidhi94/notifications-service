package models

import "time"

// User represents a user entity from the User Service.
// This structure matches the response from User Service API.
type User struct {
	UserID                  string                  `json:"user_id"`
	OrgID                   string                  `json:"org_id"` // Organization identifier (added for caching)
	Email                   string                  `json:"email"`
	Phone                   string                  `json:"phone"`
	Name                    string                  `json:"name"`
	Roles                   []string                `json:"roles"`
	NotificationPreferences NotificationPreferences `json:"notification_preferences"`
	LastSyncedAt            time.Time               `json:"-"` // Cache freshness timestamp (internal only)
}

// NotificationPreferences defines a user's notification delivery preferences.
// Managed by User Service, consumed by Notification Service.
type NotificationPreferences struct {
	Channels     []string `json:"channels"`       // Enabled channels (e.g., ["email", "in-app"])
	DoNotDisturb bool     `json:"do_not_disturb"` // Whether to suppress non-critical notifications
	Timezone     string   `json:"timezone"`       // User's timezone for scheduling
}

// Recipient contains the essential delivery information for a notification recipient.
// Extracted from User model for channel delivery operations.
type Recipient struct {
	UserID string // User identifier
	Email  string // Email address for email channel
	Phone  string // Phone number for SMS channel
	Name   string // Display name for personalization
}

// ToRecipient converts a User to a Recipient for delivery operations.
func (u *User) ToRecipient() Recipient {
	return Recipient{
		UserID: u.UserID,
		Email:  u.Email,
		Phone:  u.Phone,
		Name:   u.Name,
	}
}

// HasChannel checks if the user has enabled a specific notification channel.
func (u *User) HasChannel(channel string) bool {
	for _, ch := range u.NotificationPreferences.Channels {
		if ch == channel {
			return true
		}
	}
	return false
}
