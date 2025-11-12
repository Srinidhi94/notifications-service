# WideField Notification Service - MVP

A scalable, event-driven notification service built with Go, Kafka, and PostgreSQL for the WideField IAM Monitoring Platform.

## 🎯 Overview

The Notification Service MVP demonstrates a complete end-to-end notification workflow:
- **Consumes events** from Kafka (from Rules Engine, User Service, etc.)
- **Determines recipients** based on roles and user preferences (mocked User Service API)
- **Renders templates** for different channels (mocked Template Service API)
- **Delivers notifications** via email, SMS, and in-app channels (mocked senders)
- **Maintains complete audit trail** in PostgreSQL database

## 📋 Architecture

### System Design
```
External Services (Mocked)        Notification Service (We Build)
┌───────────────────┐            ┌──────────────────────────────┐
│ User Service API  │◄──────────│ Orchestrator                 │
│ Template Svc API  │◄──────────│   ├─ User Client (mocked)   │
│ Rules Engine      │──Kafka───▶│   ├─ Template Client (mock) │
└───────────────────┘            │   └─ Routing Service        │
                                  │      └─ Channels (mocked)   │
                                  │                              │
                                  │ PostgreSQL (3 tables)        │
                                  └──────────────────────────────┘
```

### Key Components

1. **Event Consumer**: Reads from Kafka topic `notification-events`
2. **Orchestrator**: Coordinates the notification workflow
3. **Mock Clients**: Simulate external User Service and Template Service APIs
4. **Channel Senders**: Interface-based delivery (Email, SMS, In-App) - all mocked
5. **Repositories**: Database access layer for events, notifications, delivery logs

### Database Schema

**3 Tables:**
- `events` - Immutable audit log of all incoming events
- `notifications` - One record per (user, channel) combination
- `delivery_logs` - Tracks all delivery attempts with status

## 🚀 Quick Start

### Prerequisites
- Docker & Docker Compose
- Go 1.21+ (for local development)

### 1. Start All Services
```bash
docker-compose up --build
```

This starts:
- PostgreSQL (port 5432)
- Zookeeper (port 2181)
- Kafka (port 9092)
- Notification Service (no exposed port - Kafka consumer only)

### 2. Send a Test Event
```bash
chmod +x test-kafka.sh
./test-kafka.sh
```

### 3. View Logs
```bash
docker-compose logs -f notification-service
```

You should see:
```
[KAFKA CONSUMER] Received message...
[ORCHESTRATOR] Processing event: evt-...
[ORCHESTRATOR] Found 2 recipients
[MOCK EMAIL] To: admin@customer.com...
[MOCK IN-APP] User: admin-001...
[ROUTING] ✓ Delivery logged as successful
```

### 4. Verify Database
```bash
# Check events
docker exec -it notification-postgres psql -U postgres -d notifications \
  -c "SELECT event_id, event_type, severity FROM events;"

# Check notifications
docker exec -it notification-postgres psql -U postgres -d notifications \
  -c "SELECT notification_id, user_id, channel, status FROM notifications;"

# Check delivery logs
docker exec -it notification-postgres psql -U postgres -d notifications \
  -c "SELECT message FROM delivery_logs;"
```

## 📝 Event Schema

Send events to Kafka topic: `notification-events`

```json
{
  "event_id": "evt-unique-id",
  "event_type": "security.session_hijacked",
  "org_id": "org-123",
  "severity": "CRITICAL",
  "template_id": "tmpl-session-hijack",
  "notify": {
    "roles": ["admin", "security_officer"],
    "users": ["user-specific-id"]
  },
  "template_data": {
    "user_name": "John Doe",
    "detected_ip": "192.168.1.100"
  },
  "timestamp": "2024-01-15T10:30:25Z",
  "source_service": "rules_engine"
}
```

**Severity Levels:**
- `CRITICAL` - Immediate attention (session hijacked, OAuth token stolen)
- `HIGH` - Important security events (multiple failed logins)
- `MEDIUM` - Standard notifications (user added to group)
- `LOW` - Informational (profile updated)

## 🔧 Development

### Local Build
```bash
go build -o bin/notifications-service .
```

### Run Locally (requires Postgres + Kafka running)
```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/notifications?sslmode=disable"
export KAFKA_BROKERS="localhost:9092"
export KAFKA_TOPIC="notification-events"
export KAFKA_GROUP_ID="notification-consumer-group"

./bin/notifications-service
```

### Project Structure
```
notifications-service/
├── internal/
│   ├── channels/           # Channel senders (email, SMS, in-app)
│   ├── clients/            # Mock external service clients
│   ├── config/             # Configuration management
│   ├── kafka/              # Kafka consumer
│   ├── models/             # Data models
│   ├── repositories/       # Database access layer
│   └── services/           # Business logic (orchestrator, routing)
├── docs/                   # Documentation (PRD, Architecture)
├── docker-compose.yml      # Docker orchestration
├── Dockerfile              # Container image
├── test-event.json         # Sample test event
├── test-kafka.sh           # Test script
└── main.go                 # Application entry point
```

## 🎨 Key Features

### Mock Mode (MVP)
All external dependencies are mocked:
- ✅ **User Service**: Returns hardcoded users (2-3 admins with different preferences)
- ✅ **Template Service**: Generates mock templates based on channel
- ✅ **Email Sender**: Logs email details instead of sending via SMTP
- ✅ **SMS Sender**: Logs SMS details instead of sending via Twilio
- ✅ **In-App Sender**: Logs notification details instead of WebSocket push

### Extensibility
- **Channel Interface**: Easy to add new channels (Slack, Teams, PagerDuty)
- **User Preferences**: Array-based `channels: ["email", "in-app"]` - no schema changes
- **Template Ownership**: Each service team manages their own templates
- **Severity Routing**: Different behavior based on event severity

### Observability
- **Comprehensive Logging**: Every step logged with clear prefixes
- **Database Audit Trail**: Complete history of events, notifications, and deliveries
- **Status Tracking**: Can query notification status and delivery attempts

## 📚 Documentation

- **[PRD](docs/PRD.md)** - Product Requirements Document
- **[MVP Architecture](docs/MVP_ARCHITECTURE.md)** - Detailed technical specification
- **[TESTING](TESTING.md)** - Testing guide

## 🔄 Data Flow Example

```
1. Rules Engine detects session hijacking
   ↓
2. Publishes event to Kafka (notification-events topic)
   ↓
3. Notification Service consumes event
   ↓
4. Orchestrator:
   ├─ Calls User Service API → Gets 2 admins
   ├─ Calls Template Service API → Renders email + in-app templates
   └─ Creates 4 notifications (2 users × 2 channels)
   ↓
5. Routing Service:
   ├─ Sends via Email Sender (mocked)
   ├─ Sends via In-App Sender (mocked)
   └─ Logs all delivery attempts
   ↓
6. Database updated:
   ├─ 1 event record
   ├─ 4 notification records
   └─ 4 delivery_log records
```

## 🧪 Testing

### Manual Test
```bash
# 1. Start services
docker-compose up

# 2. Send test event
./test-kafka.sh

# 3. View logs
docker-compose logs -f notification-service

# 4. Check database
docker exec -it notification-postgres psql -U postgres -d notifications \
  -c "SELECT COUNT(*) FROM notifications;"
```

### Expected Output
- Kafka consumer logs show event received
- Orchestrator logs show 2-3 users found
- Mock channel logs show simulated delivery
- Database shows all records created

## 🛠️ Configuration

Environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `DATABASE_URL` | postgres://... | PostgreSQL connection string |
| `KAFKA_BROKERS` | localhost:9092 | Kafka broker addresses |
| `KAFKA_TOPIC` | notification-events | Topic to consume from |
| `KAFKA_GROUP_ID` | notification-consumer-group | Consumer group ID |

## 🚧 Production TODO

To make this production-ready:

1. **Replace Mock Clients**: Implement actual HTTP clients for User/Template services
2. **Real Channel Delivery**: 
   - Email: AWS SES, SendGrid, or SMTP
   - SMS: Twilio, AWS SNS
   - In-App: WebSocket server + database storage
3. **Retry Logic**: Exponential backoff for failed deliveries
4. **Dead Letter Queue**: Handle repeatedly failed notifications
5. **Monitoring**: Prometheus metrics, health checks
6. **Rate Limiting**: Per-org limits to prevent abuse
7. **Circuit Breakers**: Protect against cascade failures
8. **Digest Notifications**: Batch low-priority notifications

## 📊 Metrics

The service processes:
- Events from Kafka (validated and stored)
- Notifications per event (based on recipients × channels)
- Delivery attempts per notification

Example: 1 event → 3 recipients → 2 channels each → 6 notifications → 6 delivery logs

## 🐛 Troubleshooting

**Service won't start:**
```bash
# Check if ports are in use
lsof -i :5432  # PostgreSQL
lsof -i :9092  # Kafka

# View all logs
docker-compose logs
```

**No notifications created:**
- Check Kafka topic name matches (notification-events)
- Verify event JSON schema is correct
- Check database connection

**Database connection failed:**
```bash
# Verify Postgres is running
docker ps | grep postgres

# Test connection
docker exec -it notification-postgres psql -U postgres -d notifications -c "SELECT 1;"
```

## 📄 License

Internal WideField project.

## 👥 Team

Built for WideField Solutions IAM Monitoring Platform.

---

**Status:** ✅ MVP Complete - Ready for Testing
