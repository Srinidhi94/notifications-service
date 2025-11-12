.PHONY: help up down logs test test-all test-idempotency test-partial-failure test-critical test-low-severity db-events db-notifications db-delivery db-users db-all clean build

# Default target - show help
help:
	@echo "════════════════════════════════════════════════════════"
	@echo "  WideField Notification Service - Make Commands"
	@echo "════════════════════════════════════════════════════════"
	@echo ""
	@echo "🚀 Quick Start:"
	@echo "  make up        - Start all services (Postgres, Kafka, Service)"
	@echo "  make logs      - View service logs (follow mode)"
	@echo "  make test      - Send basic test event to Kafka"
	@echo ""
	@echo "🧪 Testing:"
	@echo "  make test-all              - Run comprehensive test suite"
	@echo "  make test-idempotency      - Test duplicate event handling"
	@echo "  make test-partial-failure  - Test per-channel retry (email fails)"
	@echo "  make test-critical         - Test CRITICAL severity event"
	@echo "  make test-low-severity     - Test LOW severity event"
	@echo ""
	@echo "📊 Database:"
	@echo "  make db-events         - View events table"
	@echo "  make db-notifications  - View notifications table"
	@echo "  make db-delivery       - View delivery_logs table"
	@echo "  make db-users          - View cached users table"
	@echo "  make db-all            - View all tables"
	@echo ""
	@echo "🛠️  Maintenance:"
	@echo "  make down      - Stop all services"
	@echo "  make clean     - Stop services and remove volumes"
	@echo "  make build     - Build Go application locally"
	@echo ""
	@echo "════════════════════════════════════════════════════════"

# Start all services with docker-compose (build if needed)
up:
	@echo "Starting WideField Notification Service..."
	@docker-compose up --build -d
	@echo ""
	@echo "✅ Services started!"
	@echo ""
	@echo "Waiting for services to be ready..."
	@sleep 5
	@echo ""
	@echo "Service status:"
	@docker-compose ps
	@echo ""
	@echo "Next steps:"
	@echo "  - Run 'make logs' to view live logs"
	@echo "  - Run 'make test' to send a test event"
	@echo ""

# Stop all services
down:
	@echo "Stopping services..."
	@docker-compose down
	@echo "✅ Services stopped"

# View logs from notification service
logs:
	@echo "Showing notification-service logs (Ctrl+C to exit)..."
	@echo "════════════════════════════════════════════════════════"
	@docker-compose logs -f notification-service

# Send basic test event to Kafka
test:
	@echo "Sending test event to Kafka..."
	@./tests/test-kafka.sh
	@echo ""
	@echo "💡 Tip: Run 'make logs' to see the processing in real-time"

# Run comprehensive test suite (all scenarios)
test-all:
	@echo "Running comprehensive test suite..."
	@echo "════════════════════════════════════════════════════════"
	@./tests/run-all-tests.sh

# Test idempotency (duplicate event handling)
test-idempotency:
	@echo "Testing idempotency (duplicate event handling)..."
	@echo "════════════════════════════════════════════════════════"
	@./tests/test-duplicate.sh

# Test partial failure handling (email fails, in-app succeeds)
test-partial-failure:
	@echo "Testing partial failure (per-channel retry)..."
	@echo "════════════════════════════════════════════════════════"
	@./tests/test-partial-failure.sh

# Test CRITICAL severity event processing
test-critical:
	@echo "Testing CRITICAL severity event..."
	@echo "════════════════════════════════════════════════════════"
	@./tests/test-critical.sh

# Test LOW severity event processing
test-low-severity:
	@echo "Testing LOW severity event..."
	@echo "════════════════════════════════════════════════════════"
	@./tests/test-low-severity.sh

# View events table
db-events:
	@echo "Events table:"
	@echo "════════════════════════════════════════════════════════"
	@docker exec -it notifications-postgres psql -U postgres -d notifications -c \
		"SELECT event_id, event_type, severity, org_id, created_at FROM events ORDER BY created_at DESC LIMIT 10;"

# View notifications table
db-notifications:
	@echo "Notifications table:"
	@echo "════════════════════════════════════════════════════════"
	@docker exec -it notifications-postgres psql -U postgres -d notifications -c \
		"SELECT notification_id, user_id, channel, status, priority, created_at FROM notifications ORDER BY created_at DESC LIMIT 20;"

# View delivery_logs table
db-delivery:
	@echo "Delivery logs:"
	@echo "════════════════════════════════════════════════════════"
	@docker exec -it notifications-postgres psql -U postgres -d notifications -c \
		"SELECT log_id, attempt_number, status, LEFT(message, 80) as message, attempted_at FROM delivery_logs ORDER BY attempted_at DESC LIMIT 20;"

# View cached users table
db-users:
	@echo "Cached Users (with freshness):"
	@echo "════════════════════════════════════════════════════════"
	@docker exec -it notifications-postgres psql -U postgres -d notifications -c \
		"SELECT user_id, LEFT(email, 30) as email, name, roles, notification_channels as channels, AGE(NOW(), last_synced_at) as cache_age FROM users ORDER BY last_synced_at DESC LIMIT 20;"

# View all tables summary
db-all:
	@echo "Database Summary:"
	@echo "════════════════════════════════════════════════════════"
	@echo ""
	@echo "Events:"
	@docker exec -it notifications-postgres psql -U postgres -d notifications -c \
		"SELECT COUNT(*) as total_events, COUNT(DISTINCT event_type) as unique_types FROM events;"
	@echo ""
	@echo "Notifications:"
	@docker exec -it notifications-postgres psql -U postgres -d notifications -c \
		"SELECT channel, status, COUNT(*) as count FROM notifications GROUP BY channel, status ORDER BY channel, status;"
	@echo ""
	@echo "Delivery Logs:"
	@docker exec -it notifications-postgres psql -U postgres -d notifications -c \
		"SELECT status, COUNT(*) as count FROM delivery_logs GROUP BY status;"
	@echo ""
	@echo "Cached Users:"
	@docker exec -it notifications-postgres psql -U postgres -d notifications -c \
		"SELECT COUNT(*) as total_users, COUNT(*) FILTER (WHERE last_synced_at > NOW() - INTERVAL '5 minutes') as fresh_users, COUNT(*) FILTER (WHERE last_synced_at <= NOW() - INTERVAL '5 minutes') as stale_users FROM users WHERE is_active = true;"

# Stop all services and remove volumes (clean slate)
clean:
	@echo "Stopping services and removing volumes..."
	@docker-compose down -v
	@echo "✅ Clean complete - all data removed"

# Build Go application locally
build:
	@echo "Building Go application..."
	@go mod tidy
	@go build -o bin/notifications-service .
	@echo "✅ Build complete: bin/notifications-service"
