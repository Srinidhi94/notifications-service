# Testing Guide - Notifications Service

## Quick Start Testing

### 1. Start All Services
```bash
make docker-up
```

Wait for all services to be healthy (~30 seconds).

### 2. Test REST API

**Create a notification via REST API:**
```bash
curl -X POST http://localhost:8080/notifications \
  -H "Content-Type: application/json" \
  -d '{"message": "Test notification from REST API"}'
```

**Expected Response:**
```json
{
  "id": 1,
  "message": "Test notification from REST API",
  "created_at": "2024-01-15T10:30:00Z",
  "events_processed_at": null
}
```

Note: `events_processed_at` is `null` because REST API only creates the notification, it doesn't process it through the orchestrator.

**Get all notifications:**
```bash
curl http://localhost:8080/notifications
```

### 3. Test Kafka Consumer with Orchestrator

**Send a test message to Kafka:**
```bash
make test-kafka
```

Or manually:
```bash
echo "Test notification from Kafka" | docker exec -i notifications-kafka \
  kafka-console-producer --broker-list localhost:9092 --topic notifications
```

### 4. View Orchestrator Logs

```bash
make docker-logs
```

**Expected log output:**
```
notifications-service  | [Orchestrator] Step 1: Notification created with ID=2, Message=Test notification from Kafka
notifications-service  | [Orchestrator] Step 2: Email data formatted for recipients
notifications-service  | [Email Service] Sending email notification...
notifications-service  | [Email Service] Subject: Notification #2
notifications-service  | [Email Service] Message: Test notification from Kafka
notifications-service  | [Email Service] Recipients: [user1@example.com user2@example.com]
notifications-service  | [Email Service] ✅ Email sent successfully!
notifications-service  | [Orchestrator] Step 4: Notification ID=2 marked as processed
```

### 5. Verify Database Records

```bash
make db-check
```

Or manually:
```bash
docker exec -it notifications-postgres psql -U postgres -d notifications \
  -c "SELECT * FROM notifications;"
```

**Expected output:**
```
 id |           message           |         created_at         |    events_processed_at
----+-----------------------------+----------------------------+----------------------------
  1 | Test notification from REST | 2024-01-15 10:30:00.123456 |
  2 | Test notification from Kafka| 2024-01-15 10:31:00.123456 | 2024-01-15 10:31:00.456789
```

**Key observations:**
- ID 1 (REST API): `events_processed_at` is NULL - not processed through orchestrator
- ID 2 (Kafka): `events_processed_at` is populated - processed through orchestrator

## Testing Workflow Comparison

### REST API Flow (Simple)
1. ✅ Create notification in DB
2. ❌ No email processing
3. ❌ No `events_processed_at` update

### Kafka Consumer Flow (Orchestrator)
1. ✅ Create notification in DB
2. ✅ Format email data
3. ✅ Send email (simulated)
4. ✅ Update `events_processed_at`

## Advanced Testing

### Test Multiple Messages
```bash
for i in {1..5}; do
  echo "Test message $i" | docker exec -i notifications-kafka \
    kafka-console-producer --broker-list localhost:9092 --topic notifications
  sleep 1
done
```

### Monitor Kafka Consumer Group
```bash
docker exec -it notifications-kafka kafka-consumer-groups \
  --bootstrap-server localhost:9092 \
  --describe \
  --group notifications-consumer-group
```

### Check Service Health
```bash
curl http://localhost:8080/health
```

**Expected response:**
```json
{"status": "healthy"}
```

## Troubleshooting

### Service not starting?
```bash
# Check container status
docker-compose ps

# View all logs
make docker-logs

# Restart services
make docker-down
make docker-up
```

### Kafka connection issues?
```bash
# Check if Kafka is ready
docker exec -it notifications-kafka kafka-broker-api-versions \
  --bootstrap-server localhost:9092

# List topics
docker exec -it notifications-kafka kafka-topics \
  --bootstrap-server localhost:9092 --list
```

### Database connection issues?
```bash
# Check PostgreSQL is running
docker exec -it notifications-postgres pg_isready -U postgres

# Connect to database
docker exec -it notifications-postgres psql -U postgres -d notifications
```

## Clean Up

```bash
# Stop services
make docker-down

# Stop services and remove volumes (clean slate)
make docker-clean
```

## Performance Testing

### Load test with multiple Kafka messages
```bash
# Send 100 messages rapidly
for i in {1..100}; do
  echo "Load test message $i - $(date)" | docker exec -i notifications-kafka \
    kafka-console-producer --broker-list localhost:9092 --topic notifications &
done
wait

# Check processing
make db-check
```

### Expected behavior:
- All 100 notifications should be created
- All should have `events_processed_at` populated
- Check logs to verify no errors during processing

## What to Look For

### ✅ Success Indicators:
- Notifications created with sequential IDs
- Orchestrator logs show all 4 steps
- Email sent logs appear
- `events_processed_at` is populated
- No error messages in logs

### ❌ Failure Indicators:
- Null `events_processed_at` for Kafka messages
- Error messages in orchestrator logs
- Database connection errors
- Kafka consumer not receiving messages

## API Endpoints Reference

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Health check |
| GET | `/notifications` | Get all notifications |
| GET | `/notifications/{id}` | Get notification by ID |
| POST | `/notifications` | Create notification (no processing) |

## Environment Variables

If running locally without Docker:

```bash
export SERVER_PORT=8080
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/notifications?sslmode=disable"
export KAFKA_BROKERS="localhost:9092"
export KAFKA_TOPIC="notifications"
export KAFKA_GROUP_ID="notifications-consumer-group"
```
