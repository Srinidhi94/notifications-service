package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"notifications-service/internal/models"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NotificationRepository defines database operations for notifications.
type NotificationRepository interface {
	Create(ctx context.Context, notification *models.Notification) error
	UpdateStatus(ctx context.Context, notificationID string, status string) error
	GetByEventID(ctx context.Context, eventID string) ([]*models.Notification, error)
	GetByID(ctx context.Context, notificationID string) (*models.Notification, error)
	
	// Retry support methods
	UpdateRetryInfo(ctx context.Context, notificationID string, retryCount int, lastAttemptAt, nextRetryAt *time.Time) error
	GetFailedNotifications(ctx context.Context, limit int) ([]*models.Notification, error)
	IncrementRetryCount(ctx context.Context, notificationID string) error
}

// notificationRepository implements NotificationRepository using PostgreSQL.
type notificationRepository struct {
	db *pgxpool.Pool
}

// NewNotificationRepository creates a new notification repository instance.
func NewNotificationRepository(db *pgxpool.Pool) NotificationRepository {
	return &notificationRepository{db: db}
}

// Create inserts a new notification into the database.
func (r *notificationRepository) Create(ctx context.Context, notification *models.Notification) error {
	// Convert content map to JSON
	contentJSON, err := json.Marshal(notification.Content)
	if err != nil {
		return fmt.Errorf("failed to marshal content: %w", err)
	}

	query := `
		INSERT INTO notifications (
			notification_id,
			event_id,
			org_id,
			user_id,
			channel,
			status,
			priority,
			content,
			created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	_, err = r.db.Exec(
		ctx,
		query,
		notification.NotificationID,
		notification.EventID,
		notification.OrgID,
		notification.UserID,
		notification.Channel,
		notification.Status,
		notification.Priority,
		contentJSON,
		notification.CreatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to insert notification: %w", err)
	}

	return nil
}

// UpdateStatus updates the status and processed_at timestamp of a notification.
func (r *notificationRepository) UpdateStatus(ctx context.Context, notificationID string, status string) error {
	query := `
		UPDATE notifications
		SET status = $1, processed_at = NOW()
		WHERE notification_id = $2
	`

	_, err := r.db.Exec(ctx, query, status, notificationID)
	if err != nil {
		return fmt.Errorf("failed to update notification status: %w", err)
	}

	return nil
}

// GetByEventID retrieves all notifications for a specific event.
func (r *notificationRepository) GetByEventID(ctx context.Context, eventID string) ([]*models.Notification, error) {
	query := `
		SELECT 
			notification_id,
			event_id,
			org_id,
			user_id,
			channel,
			status,
			priority,
			content,
			created_at,
			processed_at
		FROM notifications
		WHERE event_id = $1
		ORDER BY created_at ASC
	`

	rows, err := r.db.Query(ctx, query, eventID)
	if err != nil {
		return nil, fmt.Errorf("failed to query notifications: %w", err)
	}
	defer rows.Close()

	var notifications []*models.Notification

	for rows.Next() {
		var notification models.Notification
		var contentJSON []byte

		err := rows.Scan(
			&notification.NotificationID,
			&notification.EventID,
			&notification.OrgID,
			&notification.UserID,
			&notification.Channel,
			&notification.Status,
			&notification.Priority,
			&contentJSON,
			&notification.CreatedAt,
			&notification.ProcessedAt,
		)

		if err != nil {
			return nil, fmt.Errorf("failed to scan notification row: %w", err)
		}

		// Unmarshal content
		if err := json.Unmarshal(contentJSON, &notification.Content); err != nil {
			return nil, fmt.Errorf("failed to unmarshal content: %w", err)
		}

		notifications = append(notifications, &notification)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating notification rows: %w", err)
	}

	return notifications, nil
}

// GetByID retrieves a notification by its ID.
func (r *notificationRepository) GetByID(ctx context.Context, notificationID string) (*models.Notification, error) {
	query := `
		SELECT 
			notification_id,
			event_id,
			org_id,
			user_id,
			channel,
			status,
			priority,
			content,
			created_at,
			processed_at
		FROM notifications
		WHERE notification_id = $1
	`

	var notification models.Notification
	var contentJSON []byte

	err := r.db.QueryRow(ctx, query, notificationID).Scan(
		&notification.NotificationID,
		&notification.EventID,
		&notification.OrgID,
		&notification.UserID,
		&notification.Channel,
		&notification.Status,
		&notification.Priority,
		&contentJSON,
		&notification.CreatedAt,
		&notification.ProcessedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to query notification: %w", err)
	}

	// Unmarshal content
	if err := json.Unmarshal(contentJSON, &notification.Content); err != nil {
		return nil, fmt.Errorf("failed to unmarshal content: %w", err)
	}

	return &notification, nil
}

// UpdateRetryInfo updates retry-related metadata for a notification.
// Used when marking a notification for retry after a failed delivery attempt.
func (r *notificationRepository) UpdateRetryInfo(ctx context.Context, notificationID string, retryCount int, lastAttemptAt, nextRetryAt *time.Time) error {
	query := `
		UPDATE notifications
		SET 
			retry_count = $2,
			last_attempt_at = $3,
			next_retry_at = $4
		WHERE notification_id = $1
	`

	_, err := r.db.Exec(ctx, query, notificationID, retryCount, lastAttemptAt, nextRetryAt)
	if err != nil {
		return fmt.Errorf("failed to update retry info: %w", err)
	}

	return nil
}

// GetFailedNotifications retrieves notifications eligible for retry processing.
// Filters notifications with status='failed', next_retry_at <= current time, and retry_count < 3.
// Results are ordered by next_retry_at (earliest retries first) to prioritize time-sensitive failures.
// This method is designed for use by a future retry worker service.
//
// Parameters:
//   - limit: Maximum number of notifications to retrieve per query
//
// Returns:
//   - Slice of Notification pointers ready for retry attempt
//   - Error if database query fails
func (r *notificationRepository) GetFailedNotifications(ctx context.Context, limit int) ([]*models.Notification, error) {
	query := `
		SELECT 
			notification_id,
			event_id,
			org_id,
			user_id,
			channel,
			status,
			priority,
			content,
			created_at,
			processed_at,
			retry_count,
			last_attempt_at,
			next_retry_at
		FROM notifications
		WHERE status = 'failed' 
		  AND (next_retry_at IS NULL OR next_retry_at <= NOW())
		  AND retry_count < 3
		ORDER BY next_retry_at ASC NULLS FIRST
		LIMIT $1
	`

	rows, err := r.db.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query failed notifications: %w", err)
	}
	defer rows.Close()

	var notifications []*models.Notification
	for rows.Next() {
		var notification models.Notification
		var contentJSON []byte

		err := rows.Scan(
			&notification.NotificationID,
			&notification.EventID,
			&notification.OrgID,
			&notification.UserID,
			&notification.Channel,
			&notification.Status,
			&notification.Priority,
			&contentJSON,
			&notification.CreatedAt,
			&notification.ProcessedAt,
			&notification.RetryCount,
			&notification.LastAttemptAt,
			&notification.NextRetryAt,
		)

		if err != nil {
			return nil, fmt.Errorf("failed to scan notification row: %w", err)
		}

		// Unmarshal content
		if err := json.Unmarshal(contentJSON, &notification.Content); err != nil {
			return nil, fmt.Errorf("failed to unmarshal content: %w", err)
		}

		notifications = append(notifications, &notification)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating notification rows: %w", err)
	}

	return notifications, nil
}

// IncrementRetryCount atomically increments the retry counter for a notification.
// Used when attempting a retry to track the number of attempts made.
func (r *notificationRepository) IncrementRetryCount(ctx context.Context, notificationID string) error {
	query := `
		UPDATE notifications
		SET retry_count = retry_count + 1
		WHERE notification_id = $1
	`

	_, err := r.db.Exec(ctx, query, notificationID)
	if err != nil {
		return fmt.Errorf("failed to increment retry count: %w", err)
	}

	return nil
}
