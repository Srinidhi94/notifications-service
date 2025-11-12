package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"notifications-service/internal/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EventRepository defines database operations for events.
type EventRepository interface {
	Create(ctx context.Context, event *models.Event) error
	GetByID(ctx context.Context, eventID string) (*models.Event, error)
	GetByOrgID(ctx context.Context, orgID string, limit int) ([]*models.Event, error)
	Exists(ctx context.Context, eventID string) (bool, error)
}

// eventRepository implements EventRepository using PostgreSQL.
type eventRepository struct {
	db *pgxpool.Pool
}

// NewEventRepository creates a new event repository instance.
func NewEventRepository(db *pgxpool.Pool) EventRepository {
	return &eventRepository{db: db}
}

// Create inserts a new event into the database.
// Events are immutable audit logs - never updated or deleted.
func (r *eventRepository) Create(ctx context.Context, event *models.Event) error {
	// Convert notify targets and metadata to JSON
	_, err := json.Marshal(event.Notify)
	if err != nil {
		return fmt.Errorf("failed to marshal notify targets: %w", err)
	}

	// Build payload map
	payload := map[string]interface{}{
		"notify":        event.Notify,
		"template_data": event.TemplateData,
		"metadata":      event.Metadata,
	}

	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	query := `
		INSERT INTO events (
			event_id,
			event_type,
			org_id,
			severity,
			template_id,
			payload,
			created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	_, err = r.db.Exec(
		ctx,
		query,
		event.EventID,
		event.EventType,
		event.OrgID,
		event.Severity,
		event.TemplateID,
		payloadJSON,
		event.Timestamp,
	)

	if err != nil {
		return fmt.Errorf("failed to insert event: %w", err)
	}

	return nil
}

// GetByID retrieves an event by its ID.
func (r *eventRepository) GetByID(ctx context.Context, eventID string) (*models.Event, error) {
	query := `
		SELECT 
			event_id,
			event_type,
			org_id,
			severity,
			template_id,
			payload,
			created_at
		FROM events
		WHERE event_id = $1
	`

	var event models.Event
	var payloadJSON []byte

	err := r.db.QueryRow(ctx, query, eventID).Scan(
		&event.EventID,
		&event.EventType,
		&event.OrgID,
		&event.Severity,
		&event.TemplateID,
		&payloadJSON,
		&event.Timestamp,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to query event: %w", err)
	}

	// Unmarshal payload
	var payload map[string]interface{}
	if err := json.Unmarshal(payloadJSON, &payload); err != nil {
		return nil, fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	// Extract fields from payload
	if notify, ok := payload["notify"].(map[string]interface{}); ok {
		notifyJSON, _ := json.Marshal(notify)
		json.Unmarshal(notifyJSON, &event.Notify)
	}

	if templateData, ok := payload["template_data"].(map[string]interface{}); ok {
		event.TemplateData = templateData
	}

	if metadata, ok := payload["metadata"].(map[string]interface{}); ok {
		event.Metadata = metadata
	}

	// Set source service from metadata if available
	if event.Metadata != nil {
		if source, ok := event.Metadata["source_service"].(string); ok {
			event.SourceService = source
		}
	}

	return &event, nil
}

// GetByOrgID retrieves recent events for an organization.
// Returns events ordered by created_at descending (most recent first).
func (r *eventRepository) GetByOrgID(ctx context.Context, orgID string, limit int) ([]*models.Event, error) {
	if limit <= 0 {
		limit = 100 // Default limit
	}

	query := `
		SELECT 
			event_id,
			event_type,
			org_id,
			severity,
			template_id,
			payload,
			created_at
		FROM events
		WHERE org_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`

	rows, err := r.db.Query(ctx, query, orgID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query events: %w", err)
	}
	defer rows.Close()

	var events []*models.Event

	for rows.Next() {
		var event models.Event
		var payloadJSON []byte

		err := rows.Scan(
			&event.EventID,
			&event.EventType,
			&event.OrgID,
			&event.Severity,
			&event.TemplateID,
			&payloadJSON,
			&event.Timestamp,
		)

		if err != nil {
			return nil, fmt.Errorf("failed to scan event row: %w", err)
		}

		// Unmarshal payload
		var payload map[string]interface{}
		if err := json.Unmarshal(payloadJSON, &payload); err != nil {
			return nil, fmt.Errorf("failed to unmarshal payload: %w", err)
		}

		// Extract fields from payload
		if notify, ok := payload["notify"].(map[string]interface{}); ok {
			notifyJSON, _ := json.Marshal(notify)
			json.Unmarshal(notifyJSON, &event.Notify)
		}

		if templateData, ok := payload["template_data"].(map[string]interface{}); ok {
			event.TemplateData = templateData
		}

		if metadata, ok := payload["metadata"].(map[string]interface{}); ok {
			event.Metadata = metadata
		}

		events = append(events, &event)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating event rows: %w", err)
	}

	return events, nil
}

// Exists checks if an event with the given ID already exists in the database.
// Used for idempotency checking to prevent duplicate event processing.
func (r *eventRepository) Exists(ctx context.Context, eventID string) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM events WHERE event_id = $1)`
	
	var exists bool
	err := r.db.QueryRow(ctx, query, eventID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check event existence: %w", err)
	}
	
	return exists, nil
}
