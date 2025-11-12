package repositories

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"notifications-service/internal/models"
)

// UserRepository handles database operations for cached user data.
// Implements write-through caching pattern for User Service data.
type UserRepository struct {
	db *pgxpool.Pool
}

// NewUserRepository creates a new user repository instance.
func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{db: db}
}

// GetUsersByRoles retrieves users from cache by organization and roles.
// Uses PostgreSQL array overlap operator (&&) for role matching.
// Returns empty slice if no users found (cache miss).
func (r *UserRepository) GetUsersByRoles(ctx context.Context, orgID string, roles []string) ([]models.User, error) {
	query := `
		SELECT 
			user_id, org_id, email, phone, name, roles,
			notification_channels, do_not_disturb, timezone, last_synced_at
		FROM users
		WHERE org_id = $1 
		  AND is_active = true
		  AND roles && $2
		ORDER BY name
	`

	rows, err := r.db.Query(ctx, query, orgID, roles)
	if err != nil {
		return nil, fmt.Errorf("failed to query users by roles: %w", err)
	}
	defer rows.Close()

	var users []models.User
	for rows.Next() {
		var u models.User
		var channels []string

		err := rows.Scan(
			&u.UserID, &u.OrgID, &u.Email, &u.Phone, &u.Name,
			&u.Roles, &channels,
			&u.NotificationPreferences.DoNotDisturb,
			&u.NotificationPreferences.Timezone,
			&u.LastSyncedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan user row: %w", err)
		}

		u.NotificationPreferences.Channels = channels
		users = append(users, u)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating user rows: %w", err)
	}

	return users, nil
}

// GetUserByID retrieves a single user from cache by ID.
// Returns nil if user not found (cache miss).
func (r *UserRepository) GetUserByID(ctx context.Context, userID string) (*models.User, error) {
	query := `
		SELECT 
			user_id, org_id, email, phone, name, roles,
			notification_channels, do_not_disturb, timezone, last_synced_at
		FROM users
		WHERE user_id = $1 AND is_active = true
	`

	var u models.User
	var channels []string

	err := r.db.QueryRow(ctx, query, userID).Scan(
		&u.UserID, &u.OrgID, &u.Email, &u.Phone, &u.Name,
		&u.Roles, &channels,
		&u.NotificationPreferences.DoNotDisturb,
		&u.NotificationPreferences.Timezone,
		&u.LastSyncedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil // Cache miss - not an error
		}
		return nil, fmt.Errorf("failed to get user by ID: %w", err)
	}

	u.NotificationPreferences.Channels = channels
	return &u, nil
}

// UpsertUser inserts or updates a user in the cache.
// Uses ON CONFLICT to handle concurrent writes safely.
// Updates last_synced_at to current time.
func (r *UserRepository) UpsertUser(ctx context.Context, user *models.User) error {
	query := `
		INSERT INTO users (
			user_id, org_id, email, phone, name, roles,
			notification_channels, do_not_disturb, timezone, last_synced_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		ON CONFLICT (user_id) 
		DO UPDATE SET
			org_id = EXCLUDED.org_id,
			email = EXCLUDED.email,
			phone = EXCLUDED.phone,
			name = EXCLUDED.name,
			roles = EXCLUDED.roles,
			notification_channels = EXCLUDED.notification_channels,
			do_not_disturb = EXCLUDED.do_not_disturb,
			timezone = EXCLUDED.timezone,
			last_synced_at = NOW(),
			updated_at = NOW()
	`

	_, err := r.db.Exec(ctx, query,
		user.UserID, user.OrgID, user.Email, user.Phone, user.Name,
		user.Roles, user.NotificationPreferences.Channels,
		user.NotificationPreferences.DoNotDisturb,
		user.NotificationPreferences.Timezone,
	)

	if err != nil {
		return fmt.Errorf("failed to upsert user: %w", err)
	}

	log.Printf("[USER CACHE] Stored user: %s (%s)", user.Name, user.UserID)
	return nil
}

// GetCacheStats returns cache statistics for monitoring.
// Returns total users, fresh users (< TTL), and stale users.
func (r *UserRepository) GetCacheStats(ctx context.Context, ttl time.Duration) (total int, fresh int, stale int, err error) {
	query := `
		SELECT 
			COUNT(*) as total,
			COUNT(*) FILTER (WHERE last_synced_at > NOW() - $1) as fresh,
			COUNT(*) FILTER (WHERE last_synced_at <= NOW() - $1) as stale
		FROM users 
		WHERE is_active = true
	`

	err = r.db.QueryRow(ctx, query, ttl).Scan(&total, &fresh, &stale)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("failed to get cache stats: %w", err)
	}

	return total, fresh, stale, nil
}

// IsFresh checks if a user's cache data is still fresh (within TTL).
func (r *UserRepository) IsFresh(user *models.User, ttl time.Duration) bool {
	return time.Since(user.LastSyncedAt) < ttl
}
