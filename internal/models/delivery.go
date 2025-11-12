package models

import "time"

// DeliveryLog represents a record of a notification delivery attempt.
// Tracks the outcome of each attempt to deliver a notification via a channel.
type DeliveryLog struct {
	LogID          string    `json:"log_id"`          // UUID
	NotificationID string    `json:"notification_id"` // Foreign key to notifications table
	AttemptNumber  int       `json:"attempt_number"`  // Sequential attempt counter (1, 2, 3, ...)
	Status         string    `json:"status"`          // Delivery outcome: "success" or "failed"
	Message        string    `json:"message"`         // Detailed log message or error description
	AttemptedAt    time.Time `json:"attempted_at"`    // Timestamp of delivery attempt
}

// Delivery status values for logging.
const (
	DeliveryStatusSuccess = "success" // Delivery succeeded
	DeliveryStatusFailed  = "failed"  // Delivery failed
)
