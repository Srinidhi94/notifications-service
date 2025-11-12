package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"notifications-service/internal/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NotificationRepository defines database operations for notifications.
type NotificationRepository interface {
	Create(ctx context.Context, notification *models.Notification) error
	UpdateStatus(ctx context.Context, notificationID string, status string) error
	GetByEventID(ctx context.Context, eventID string) ([]*models.Notification, error)
	GetByID(ctx context.Context, notificationID string) (*models.Notification, error)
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
