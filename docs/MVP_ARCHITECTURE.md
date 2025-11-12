# MVP Architecture: Notification Service
## Technical Specification

**Version:** 1.0

---

## 1. Overview

The MVP demonstrates a working notification flow: Kafka → Process → Mock Delivery → Database audit trail.

**Building:** Event ingestion, routing logic, mock channels, database storage, Docker deployment  
**Not Building:** Actual SMTP/Twilio, User/Template Service implementations, retry logic, UIs

---

## 2. Architecture

```
External Services (Mocked)           Notification Service (We Build)
┌──────────────────────┐            ┌─────────────────────────────────┐
│ User Service (API)   │            │ Orchestrator (business logic)   │
│         ▲            │            │   │ cache-first user lookups    │
│         │ HTTP GET   │            │   │ calls Template API (mocked) │
│         └────────────┼────────────┼───┘                             │
│     (on cache miss)  │            │                                  │
│                      │            │   Routing Service               │
│ Template Svc (API)   │            │   ↓                              │
│         ▲            │            │ ┌─────────┬──────────┬────────┐│
│         │ HTTP POST  │            │ │Email    │SMS       │In-App  ││
│         └────────────┼────────────┼─│(mock)   │(mock)    │(mock)  ││
│                      │            │ └────┬────┴────┬─────┴───┬────┘│
│ Rules Engine         │            │ Event Consumer               │
│         │ Kafka      │            │      └─────────┼─────────┘     │
│         └───────────▶│───────────▶│                ↓                │
└──────────────────────┘            │         PostgreSQL              │
                                     │   (events, notifications,       │
                                     │    delivery_logs, users)        │
                                     └─────────────────────────────────┘
```

---

## 3. Service Contracts

### 3.1 Kafka Event (from Rules Engine)

**Topic:** `notification-events`

```json
{
  "event_id": "evt-uuid",
  "event_type": "security.session_hijacked",
  "org_id": "org-123",
  "severity": "CRITICAL",
  "template_id": "tmpl-456",
  "notify": {
    "roles": ["admin"],
    "users": ["user-789"]
  },
  "template_data": {
    "user_name": "John",
    "detected_ip": "192.168.1.1"
  },
  "timestamp": "2024-01-15T10:30:00Z",
  "source_service": "rules_engine"
}
```

### 3.2 User Service API (Mocked)

**GET** `/orgs/{orgId}/users?roles=admin`

```json
{
  "users": [
    {
      "user_id": "user-123",
      "email": "admin@customer.com",
      "phone": "+1-555-0100",
      "name": "Jane Admin",
      "roles": ["admin"],
      "notification_preferences": {
        "channels": ["email", "in-app"]
      }
    }
  ]
}
```

### 3.3 Template Service API (Mocked)

**POST** `/templates/{templateId}/render`

```json
{
  "channel": "email",
  "data": {"user_name": "John"}
}
```

**Response:**
```json
{
  "rendered_content": {
    "subject": "🚨 Session Hijacking Detected",
    "body_html": "<html>...",
    "body_text": "Alert: Session hijacked..."
  }
}
```

---

## 4. Database Schema

```sql
-- Immutable event log
CREATE TABLE events (
  event_id UUID PRIMARY KEY,
  event_type VARCHAR(100),
  org_id UUID,
  severity VARCHAR(20),
  template_id VARCHAR(50),
  payload JSONB,
  created_at TIMESTAMP DEFAULT NOW()
);

-- One per user per channel
CREATE TABLE notifications (
  notification_id UUID PRIMARY KEY,
  event_id UUID REFERENCES events(event_id),
  org_id UUID,
  user_id UUID,
  channel VARCHAR(20), -- 'email', 'sms', 'in-app'
  status VARCHAR(20),  -- 'pending', 'sent', 'failed'
  priority INT,
  content JSONB,
  created_at TIMESTAMP DEFAULT NOW(),
  processed_at TIMESTAMP
);

-- Delivery tracking
CREATE TABLE delivery_logs (
  log_id UUID PRIMARY KEY,
  notification_id UUID REFERENCES notifications(notification_id),
  attempt_number INT,
  status VARCHAR(20), -- 'success', 'failed'
  message TEXT,
  attempted_at TIMESTAMP DEFAULT NOW()
);

-- User cache (reduces API calls by ~95%)
CREATE TABLE users (
  user_id VARCHAR(100) PRIMARY KEY,
  org_id VARCHAR(100),
  email VARCHAR(255),
  phone VARCHAR(50),
  name VARCHAR(255),
  roles TEXT[],                    -- Array of roles
  notification_channels TEXT[],    -- Array of enabled channels
  do_not_disturb BOOLEAN,
  timezone VARCHAR(50),
  last_synced_at TIMESTAMP,        -- Cache freshness (5-min TTL)
  is_active BOOLEAN DEFAULT true
);
CREATE INDEX idx_users_org_roles ON users USING GIN(roles);
```

**Caching:** The `users` table caches User Service data locally with a 5-minute TTL. This reduces User Service API calls from ~1000/hour to ~50/hour while improving response time from 50ms to 2-5ms.

---

## 5. Key Components

### 5.1 Event Consumer
- Reads from Kafka
- Validates schema
- Stores in `events` table
- Passes to Orchestrator

### 5.2 Orchestrator
```go
ProcessEvent(event):
  1. Get recipients (cache-first, API on miss)
  2. For each recipient:
     For each channel in preferences:
       - Render template (mocked)
       - Create notification record
       - Send via channel (mocked)
  3. Update delivery logs
```

**Note:** User lookups check local cache first. If data is fresh (< 5 minutes), no API call is made. Stale or missing data triggers an API call and refreshes the cache.

### 5.3 Channel Interface
```go
type ChannelSender interface {
    Send(ctx, recipient, content) error
    GetChannelType() string
}

// Implementations (all mocked)
type EmailSender struct {}  // logs "Would send email..."
type SMSSender struct {}    // logs "Would send SMS..."
type InAppSender struct {}  // logs "Would write to DB..."
```

---

## 6. Data Flow Example

```
1. Rules Engine publishes event to Kafka
   {event_type: "security.session_hijacked", org_id: "org-abc", ...}

2. Event Consumer reads, stores in events table

3. Orchestrator calls User Service API (mock returns 2 admins)
   Admin 1 channels: ["email", "in-app"]
   Admin 2 channels: ["email", "sms"]

4. Orchestrator calls Template Service (mock returns rendered HTML/text)

5. Creates 4 notification records:
   - Admin 1: email, in-app
   - Admin 2: email, sms

6. Channel Senders execute (all mocked):
   [MOCK EMAIL] To: admin1@customer.com, Subject: "🚨 Alert"
   [MOCK IN-APP] User: admin1-id, Title: "Session Hijacking"
   [MOCK EMAIL] To: admin2@customer.com
   [MOCK SMS] To: +1-555-0100, Message: "ALERT: ..."

7. delivery_logs table records:
   4 rows with status='success', message="[MOCK] ..."

8. notifications table updated:
   4 rows with status='sent', processed_at=NOW()
```

**Observable Output:**
- Logs show mock deliveries
- Database has 1 event, 4 notifications, 4 delivery logs
- Can query DB to verify flow

---

## 7. Docker Deployment

**docker-compose.yml:**
```yaml
services:
  postgres:
    image: postgres:15-alpine
    environment:
      POSTGRES_DB: notifications
    ports: ["5432:5432"]
    
  zookeeper:
    image: confluentinc/cp-zookeeper:7.5.0
    environment:
      ZOOKEEPER_CLIENT_PORT: 2181
    
  kafka:
    image: confluentinc/cp-kafka:7.5.0
    depends_on: [zookeeper]
    ports: ["9092:9092"]
    environment:
      KAFKA_ZOOKEEPER_CONNECT: zookeeper:2181
      KAFKA_ADVERTISED_LISTENERS: PLAINTEXT://localhost:9092
    
  notification-service:
    build: .
    depends_on: [postgres, kafka]
    environment:
      DATABASE_URL: postgres://postgres:postgres@postgres:5432/notifications
      KAFKA_BROKERS: kafka:9092
      KAFKA_TOPIC: notification-events
      KAFKA_GROUP_ID: notification-consumer-group
```

---

## 8. Testing

**Start services:**
```bash
make up
```

**Send test event:**
```bash
make test
```

**Verify logs:**
```bash
make logs
```

**Verify database:**
```bash
make db-events
make db-notifications
make db-delivery
make db-all
```

See [TESTING.md](TESTING.md) for comprehensive testing guide.

---

## 9. File Structure

```
notifications-service/
├── main.go                      # Entry point, DI wiring, schema
├── internal/
│   ├── config/config.go
│   ├── models/
│   │   ├── event.go
│   │   ├── notification.go
│   │   ├── user.go
│   │   ├── template.go
│   │   ├── delivery.go
│   │   └── errors.go
│   ├── clients/                 # Mock external services
│   │   ├── user_service_client.go
│   │   └── template_service_client.go
│   ├── kafka/consumer.go
│   ├── repositories/
│   │   ├── event_repository.go
│   │   ├── notification_repository.go
│   │   └── delivery_log_repository.go
│   ├── services/
│   │   ├── orchestrator.go
│   │   └── routing_service.go
│   └── channels/                # Mock senders
│       ├── channel.go           # Interface + registry
│       ├── email_sender.go      # Mock
│       ├── sms_sender.go        # Mock
│       └── inapp_sender.go      # Mock
├── docs/
│   ├── PRD.md
│   ├── MVP_ARCHITECTURE.md
│   ├── TESTING.md
│   └── FUTURE_ENHANCEMENTS.md
├── tests/
│   ├── test-kafka.sh
│   ├── test-event.json
│   └── full-test.sh
├── docker-compose.yml
├── Dockerfile
├── Makefile
└── README.md
```

---

## 10. Success Criteria

✅ Event consumed from Kafka  
✅ Stored in events table  
✅ Notifications created per user/channel  
✅ Mock logs show delivery attempts  
✅ delivery_logs table populated  
✅ Complete audit trail queryable  
✅ Docker Compose works end-to-end

---

## 11. Future Enhancements

See [FUTURE_ENHANCEMENTS.md](FUTURE_ENHANCEMENTS.md) for detailed production roadmap including:
- Async worker pattern with retry logic
- Real channel integrations (SendGrid, Twilio, WebSocket)
- Circuit breakers and rate limiting
- Caching strategy with Redis
- Monitoring and metrics (Prometheus/Grafana)
- Security enhancements (encryption, PII masking)
- Performance optimizations
- Timeline and cost estimates
