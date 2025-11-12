package main

import (
	"context"
	"fmt"
	"log"
	"notifications-service/internal/channels"
	"notifications-service/internal/clients"
	"notifications-service/internal/config"
	"notifications-service/internal/kafka"
	"notifications-service/internal/repositories"
	"notifications-service/internal/services"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	log.Println("═══════════════════════════════════════════════════════════")
	log.Println("   WideField Notification Service - MVP")
	log.Println("═══════════════════════════════════════════════════════════")

	// Load configuration
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("❌ Invalid configuration: %v", err)
	}
	log.Println("✓ Configuration loaded")

	// Initialize database connection
	dbPool, err := initDatabase(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}
	defer dbPool.Close()
	log.Println("✓ Database connected")

	// Initialize database schema
	if err := createSchema(dbPool); err != nil {
		log.Fatalf("❌ Failed to create schema: %v", err)
	}
	log.Println("✓ Database schema ready")

	// Initialize dependencies with Dependency Injection
	log.Println("Initializing components...")

	// Repositories
	eventRepo := repositories.NewEventRepository(dbPool)
	notificationRepo := repositories.NewNotificationRepository(dbPool)
	deliveryLogRepo := repositories.NewDeliveryLogRepository(dbPool)
	userRepo := repositories.NewUserRepository(dbPool)

	// Mock clients for external services
	mockUserClient := clients.NewMockUserServiceClient()
	cachedUserClient := clients.NewCachedUserServiceClient(mockUserClient, userRepo) // Wrap with cache
	templateClient := clients.NewMockTemplateServiceClient()

	// Channel registry with mock senders
	channelRegistry := channels.NewChannelRegistry()

	// Services
	routingService := services.NewRoutingService(notificationRepo, deliveryLogRepo, channelRegistry)
	orchestrator := services.NewOrchestrator(eventRepo, cachedUserClient, templateClient, routingService)

	log.Println("✓ All components initialized")

	// Initialize Kafka consumer
	kafkaConsumer := kafka.NewConsumer(
		cfg.KafkaBrokers,
		cfg.KafkaTopic,
		cfg.KafkaGroupID,
		orchestrator,
	)

	// Start Kafka consumer in a goroutine
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		if err := kafkaConsumer.Start(ctx); err != nil {
			log.Printf("❌ Kafka consumer error: %v", err)
		}
	}()

	log.Println("═══════════════════════════════════════════════════════════")
	log.Println("✅ Notification Service is running")
	log.Println("   Kafka Topic:", cfg.KafkaTopic)
	log.Println("   Kafka Brokers:", cfg.KafkaBrokers)
	log.Println("   Press Ctrl+C to stop")
	log.Println("═══════════════════════════════════════════════════════════")

	// Wait for interrupt signal to gracefully shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("═══════════════════════════════════════════════════════════")
	log.Println("Shutting down gracefully...")

	// Cancel context to stop Kafka consumer
	cancel()

	// Give Kafka consumer time to finish processing current message
	time.Sleep(2 * time.Second)

	// Close Kafka consumer
	if err := kafkaConsumer.Close(); err != nil {
		log.Printf("⚠ Error closing Kafka consumer: %v", err)
	}

	log.Println("✓ Service stopped successfully")
	log.Println("═══════════════════════════════════════════════════════════")
}

// initDatabase creates and tests a PostgreSQL connection pool.
func initDatabase(databaseURL string) (*pgxpool.Pool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("unable to create connection pool: %w", err)
	}

	// Test connection
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("unable to ping database: %w", err)
	}

	return pool, nil
}

// createSchema creates all required database tables.
// Tables are created if they don't exist (idempotent).
func createSchema(pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Table 1: events - Immutable audit log of all events
	eventsTable := `
		CREATE TABLE IF NOT EXISTS events (
			event_id VARCHAR(100) PRIMARY KEY,
			event_type VARCHAR(100) NOT NULL,
			org_id VARCHAR(100) NOT NULL,
			severity VARCHAR(20) NOT NULL CHECK (severity IN ('CRITICAL', 'HIGH', 'MEDIUM', 'LOW')),
			template_id VARCHAR(50) NOT NULL,
			payload JSONB NOT NULL,
			created_at TIMESTAMP NOT NULL
		);
		
		CREATE INDEX IF NOT EXISTS idx_events_org_id ON events(org_id);
		CREATE INDEX IF NOT EXISTS idx_events_created_at ON events(created_at DESC);
		CREATE INDEX IF NOT EXISTS idx_events_event_type ON events(event_type);
	`

	if _, err := pool.Exec(ctx, eventsTable); err != nil {
		return fmt.Errorf("failed to create events table: %w", err)
	}

	// Table 2: notifications - One record per user per channel
	notificationsTable := `
		CREATE TABLE IF NOT EXISTS notifications (
			notification_id VARCHAR(100) PRIMARY KEY,
			event_id VARCHAR(100) NOT NULL,
			org_id VARCHAR(100) NOT NULL,
			user_id VARCHAR(100) NOT NULL,
			channel VARCHAR(20) NOT NULL CHECK (channel IN ('email', 'sms', 'in-app')),
			status VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed')),
			priority INTEGER NOT NULL,
			content JSONB NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT NOW(),
			processed_at TIMESTAMP,
			
			-- Retry metadata for per-channel retry support
			retry_count INTEGER NOT NULL DEFAULT 0,
			last_attempt_at TIMESTAMP,
			next_retry_at TIMESTAMP,
			
			-- Foreign key to events
			CONSTRAINT fk_event FOREIGN KEY (event_id) REFERENCES events(event_id) ON DELETE CASCADE
		);
		
		CREATE INDEX IF NOT EXISTS idx_notifications_event_id ON notifications(event_id);
		CREATE INDEX IF NOT EXISTS idx_notifications_user_id ON notifications(user_id);
		CREATE INDEX IF NOT EXISTS idx_notifications_status ON notifications(status);
		CREATE INDEX IF NOT EXISTS idx_notifications_org_created ON notifications(org_id, created_at DESC);
		CREATE INDEX IF NOT EXISTS idx_notifications_retry ON notifications(status, next_retry_at) WHERE status = 'failed';
	`

	if _, err := pool.Exec(ctx, notificationsTable); err != nil {
		return fmt.Errorf("failed to create notifications table: %w", err)
	}

	// Table 3: delivery_logs - Tracks all delivery attempts
	deliveryLogsTable := `
		CREATE TABLE IF NOT EXISTS delivery_logs (
			log_id VARCHAR(100) PRIMARY KEY,
			notification_id VARCHAR(100) NOT NULL,
			attempt_number INTEGER NOT NULL,
			status VARCHAR(20) NOT NULL CHECK (status IN ('success', 'failed')),
			message TEXT,
			attempted_at TIMESTAMP NOT NULL DEFAULT NOW(),
			
			-- Foreign key to notifications
			CONSTRAINT fk_notification FOREIGN KEY (notification_id) REFERENCES notifications(notification_id) ON DELETE CASCADE
		);
		
		CREATE INDEX IF NOT EXISTS idx_delivery_logs_notification_id ON delivery_logs(notification_id);
		CREATE INDEX IF NOT EXISTS idx_delivery_logs_attempted_at ON delivery_logs(attempted_at DESC);
	`

	if _, err := pool.Exec(ctx, deliveryLogsTable); err != nil {
		return fmt.Errorf("failed to create delivery_logs table: %w", err)
	}

	// Table 4: users - Cached user data from User Service
	usersTable := `
		CREATE TABLE IF NOT EXISTS users (
			user_id VARCHAR(100) PRIMARY KEY,
			org_id VARCHAR(100) NOT NULL,
			email VARCHAR(255) NOT NULL,
			phone VARCHAR(50),
			name VARCHAR(255) NOT NULL,
			roles TEXT[] NOT NULL,
			notification_channels TEXT[] NOT NULL,
			do_not_disturb BOOLEAN DEFAULT false,
			timezone VARCHAR(50) DEFAULT 'UTC',
			last_synced_at TIMESTAMP NOT NULL DEFAULT NOW(),
			is_active BOOLEAN DEFAULT true,
			created_at TIMESTAMP DEFAULT NOW(),
			updated_at TIMESTAMP DEFAULT NOW()
		);
		
		CREATE INDEX IF NOT EXISTS idx_users_org_id ON users(org_id);
		CREATE INDEX IF NOT EXISTS idx_users_org_roles ON users(org_id) WHERE is_active = true;
		CREATE INDEX IF NOT EXISTS idx_users_last_synced ON users(last_synced_at) WHERE is_active = true;
		CREATE INDEX IF NOT EXISTS idx_users_roles_gin ON users USING GIN(roles);
	`

	if _, err := pool.Exec(ctx, usersTable); err != nil {
		return fmt.Errorf("failed to create users table: %w", err)
	}

	return nil
}
