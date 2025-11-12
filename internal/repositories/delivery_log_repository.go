package repositories

import (
	"context"
	"fmt"
	"notifications-service/internal/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DeliveryLogRepository defines database operations for delivery logs.
type DeliveryLogRepository interface {
	Create(ctx context.Context, log *models.DeliveryLog) error
	GetByNotificationID(ctx context.Context, notificationID string) ([]*models.DeliveryLog, error)
}

// deliveryLogRepository implements DeliveryLogRepository using PostgreSQL.
type deliveryLogRepository struct {
	db *pgxpool.Pool
}

// NewDeliveryLogRepository creates a new delivery log repository instance.
func NewDeliveryLogRepository(db *pgxpool.Pool) DeliveryLogRepository {
	return &deliveryLogRepository{db: db}
}

// Create inserts a new delivery log entry into the database.
func (r *deliveryLogRepository) Create(ctx context.Context, log *models.DeliveryLog) error {
	query := `
		INSERT INTO delivery_logs (
			log_id,
			notification_id,
			attempt_number,
			status,
			message,
			attempted_at
		) VALUES ($1, $2, $3, $4, $5, $6)
	`

	_, err := r.db.Exec(
		ctx,
		query,
		log.LogID,
		log.NotificationID,
		log.AttemptNumber,
		log.Status,
		log.Message,
		log.AttemptedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to insert delivery log: %w", err)
	}

	return nil
}

// GetByNotificationID retrieves all delivery logs for a specific notification.
// Returns logs ordered by attempt number ascending (chronological order).
func (r *deliveryLogRepository) GetByNotificationID(ctx context.Context, notificationID string) ([]*models.DeliveryLog, error) {
	query := `
		SELECT 
			log_id,
			notification_id,
			attempt_number,
			status,
			message,
			attempted_at
		FROM delivery_logs
		WHERE notification_id = $1
		ORDER BY attempt_number ASC
	`

	rows, err := r.db.Query(ctx, query, notificationID)
	if err != nil {
		return nil, fmt.Errorf("failed to query delivery logs: %w", err)
	}
	defer rows.Close()

	var logs []*models.DeliveryLog

	for rows.Next() {
		var log models.DeliveryLog

		err := rows.Scan(
			&log.LogID,
			&log.NotificationID,
			&log.AttemptNumber,
			&log.Status,
			&log.Message,
			&log.AttemptedAt,
		)

		if err != nil {
			return nil, fmt.Errorf("failed to scan delivery log row: %w", err)
		}

		logs = append(logs, &log)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating delivery log rows: %w", err)
	}

	return logs, nil
}
