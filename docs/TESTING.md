# Testing Guide

## Overview

This document provides instructions for testing the Notification Service MVP. The service operates as a **Kafka consumer only** - there are no REST API endpoints in the current implementation.

---

## Prerequisites

- Docker and Docker Compose installed
- `jq` command-line tool (for test scripts)
- Terminal access

---

## Quick Start

### 1. Start All Services

```bash
make up
```

**What This Does:**
- Starts PostgreSQL on port 5432
- Starts Zookeeper on port 2181  
- Starts Kafka on port 9092
- Builds and starts Notification Service (Kafka consumer)
- Creates database schema automatically

**Expected Output:**
```
✅ Services started!

Service status:
notification-kafka        Up (healthy)
notification-service      Up
notifications-postgres    Up (healthy)
notifications-zookeeper   Up
```

Wait 5-10 seconds for all services to be healthy.

---

### 2. Send Test Event

```bash
make test
```

**What This Does:**
- Reads `tests/test-event.json`
- Compresses to single-line JSON
- Sends to Kafka topic `notification-events`

**Expected Output:**
```
📤 Sending test event to Kafka...

Event Details:
  Event Type: security.session_hijacked
  Severity:   CRITICAL
  Target:     All admins and security officers

✅ Event sent successfully!
```

---

### 3. View Service Logs

```bash
make logs
```

**Expected Log Flow:**
```
[KAFKA CONSUMER] ━━━━━━━━━━━━━━━━━━━━━━━━
[KAFKA CONSUMER] Received message from partition 0, offset 0
[KAFKA CONSUMER] ✓ Event validated: evt-550e8400-e29b-41d4-a716-446655440000

[ORCHESTRATOR] ═══════════════════════════════════════
[ORCHESTRATOR] Processing event: evt-550e8400-e29b-41d4-a716-446655440000
[ORCHESTRATOR] Event Type: security.session_hijacked
[ORCHESTRATOR] Severity: CRITICAL

[ORCHESTRATOR] ✓ Step 1: Event stored in database

[MOCK USER SERVICE] GET /orgs/default/users?roles=admin,security_officer
[MOCK USER SERVICE] Found 2 users matching roles

[ORCHESTRATOR] ✓ Step 2: Found 2 recipients

[MOCK TEMPLATE SERVICE] POST /templates/tmpl-session-hijack-001/render (channel=email)
[MOCK TEMPLATE SERVICE] Template rendered successfully

[ROUTING] Created notification record: ID=7f25ad57-..., Channel=email

[MOCK EMAIL SENDER] ════════════════════════════════
[MOCK EMAIL SENDER] Email Delivery (Simulated)
[MOCK EMAIL SENDER] To: Alice Admin (admin@widefield-customer.com)
[MOCK EMAIL SENDER] Subject: Security Alert: Session Hijack Detected
[MOCK EMAIL SENDER] ✅ Email would be sent via SMTP/SES

[ROUTING] ✓ Delivery logged as successful

[ORCHESTRATOR] ✓ Step 3: Created and sent 5 notifications
[ORCHESTRATOR] Event evt-... processed successfully
[KAFKA CONSUMER] ✓ Successfully processed event
```

---

### 4. Verify Database

Check all three tables:

```bash
make db-all
```

**Expected Output:**
```
Database Summary:
════════════════════════════════════════════════════════

Events:
 total_events | unique_types 
--------------+--------------
            1 |            1

Notifications:
 channel | status | count 
---------+--------+-------
 email   | sent   |     2
 in-app  | sent   |     2
 sms     | sent   |     1

Delivery Logs:
 status  | count 
---------+-------
 success |     5
```

**Verify Individual Tables:**

```bash
# Events table (immutable audit log)
make db-events

# Notifications table (one per user+channel)  
make db-notifications

# Delivery logs (tracks attempts)
make db-delivery

# Cached users (verifies cache behavior)
make db-users
```

**Verify Cache Behavior:**

The first time you run `make test`, you'll see cache MISS logs:
```
[USER CACHE] MISS: No cached users found for roles [admin security_officer] in org default
[MOCK USER SERVICE] GET /orgs/default/users?roles=[admin security_officer]
[USER CACHE] Refreshed cache with 2 users from API
```

Immediately run `make test` again - you'll see cache HIT logs:
```
[USER CACHE] HIT: Found 2 users for roles [admin security_officer] in org default (cached)
```

Check cached users:
```bash
make db-users
```

Expected: Shows 2 users with `cache_age` < 1 minute.

---

## Test Scenarios

### Scenario 1: Single CRITICAL Event

**Purpose:** Verify end-to-end flow for high-priority security alert

```bash
# 1. Clean slate
make clean && make up

# 2. Send test event
make test

# 3. Verify processing
make logs | grep "ORCHESTRATOR"
make db-all
```

**Expected Results:**
- ✅ 1 event in `events` table
- ✅ 5 notifications in `notifications` table (2 users × 2-3 channels)
- ✅ 5 delivery logs with status='success'
- ✅ All notifications have status='sent'

---

### Scenario 2: Multiple Events

**Purpose:** Verify service processes multiple events sequentially

```bash
# Send 5 test events
for i in {1..5}; do
  make test
  sleep 2
done

# Check results
make db-all
```

**Expected Results:**
- ✅ 5 events in database
- ✅ 25 notifications (5 events × 5 notifications each)
- ✅ No errors in logs
- ✅ All delivery logs show success

---

### Scenario 3: Service Restart

**Purpose:** Verify Kafka offset management and no duplicate processing

```bash
# 1. Send event
make test

# 2. Restart service
docker-compose restart notification-service

# 3. Send another event
make test

# 4. Verify no duplicates
make db-events
```

**Expected Results:**
- ✅ Only 2 events in database (no duplicates)
- ✅ Service resumes from last committed offset
- ✅ No reprocessing of old events

---

## Troubleshooting

### Issue: Service Not Starting

**Check Container Status:**
```bash
docker-compose ps
```

**View All Logs:**
```bash
docker-compose logs
```

**Common Causes:**
- PostgreSQL not ready (wait 10 seconds)
- Port conflicts (5432, 9092, 2181)
- Docker daemon not running

**Solution:**
```bash
make down
make clean
make up
```

---

### Issue: Events Not Processing

**Symptoms:**
- `make test` succeeds but no logs
- Database tables empty

**Diagnose:**

1. **Check Kafka connectivity:**
```bash
docker exec -it notification-kafka kafka-broker-api-versions \
  --bootstrap-server kafka:9092
```

2. **List Kafka topics:**
```bash
docker exec -it notification-kafka kafka-topics \
  --bootstrap-server kafka:9092 --list
```

3. **Check consumer group:**
```bash
docker exec -it notification-kafka kafka-consumer-groups \
  --bootstrap-server kafka:9092 \
  --describe \
  --group notification-consumer-group
```

4. **View service logs:**
```bash
make logs
```

---

### Issue: Database Connection Failed

**Check PostgreSQL:**
```bash
docker exec -it notifications-postgres pg_isready -U postgres
```

**Test Connection:**
```bash
docker exec -it notifications-postgres psql -U postgres -d notifications \
  -c "SELECT 1;"
```

**View Tables:**
```bash
docker exec -it notifications-postgres psql -U postgres -d notifications \
  -c "\dt"
```

---

### Issue: Test Script Fails

**Error:** `test-event.json not found`

**Cause:** Script path incorrect

**Solution:**
```bash
# Verify file exists
ls -la tests/test-event.json

# Run from project root
pwd  # Should be /path/to/notifications-service
make test
```

---

## Performance Testing

### Load Test: 100 Events

```bash
# Send 100 events rapidly
for i in {1..100}; do
  make test &
done
wait

# Check processing
make db-all
```

**Expected Results:**
- ✅ 100 events processed
- ✅ 500 notifications created
- ✅ Consumer lag returns to 0
- ✅ No errors in logs

**Monitor Consumer Lag:**
```bash
docker exec -it notification-kafka kafka-consumer-groups \
  --bootstrap-server kafka:9092 \
  --describe \
  --group notification-consumer-group
```

---

## Makefile Commands Reference

| Command | Description |
|---------|-------------|
| `make help` | Show all available commands |
| `make up` | Start all services (build if needed) |
| `make down` | Stop all services |
| `make logs` | View notification-service logs (follow mode) |
| `make test` | Send test event to Kafka |
| `make db-events` | View events table |
| `make db-notifications` | View notifications table |
| `make db-delivery` | View delivery_logs table |
| `make db-users` | View cached users table with cache age |
| `make db-all` | View summary of all tables |
| `make clean` | Stop services and remove volumes |
| `make build` | Build Go application locally |

---

## Test Event Schema

The test event located at `tests/test-event.json`:

```json
{
  "event_id": "evt-550e8400-e29b-41d4-a716-446655440000",
  "event_type": "security.session_hijacked",
  "org_id": "default",
  "severity": "CRITICAL",
  "template_id": "tmpl-session-hijack-001",
  "notify": {
    "roles": ["admin", "security_officer"],
    "users": []
  },
  "template_data": {
    "user_name": "John Doe",
    "detected_ip": "192.168.1.100",
    "original_ip": "10.0.0.50",
    "session_id": "sess-xyz789",
    "detection_time": "2024-01-15T10:30:25Z",
    "detection_confidence": 0.95
  },
  "timestamp": "2024-01-15T10:30:25Z",
  "source_service": "rules_engine",
  "metadata": {
    "alert_id": "alert-12345",
    "rule_id": "rule-hijack-001"
  }
}
```

**Severity Levels:**
- `CRITICAL` - Session hijacking, OAuth token theft (priority 1)
- `HIGH` - Multiple failed logins, suspicious activity (priority 2)
- `MEDIUM` - User added to group, role changes (priority 3)
- `LOW` - Profile updates, routine changes (priority 4)

---

## Expected Database State

After running `make test` once:

### Events Table
```
                 event_id                 |        event_type        | severity | org_id
------------------------------------------+--------------------------+----------+---------
 evt-550e8400-e29b-41d4-a716-446655440000 | security.session_hijacked| CRITICAL | default
```

### Notifications Table
```
           notification_id            |    user_id     | channel | status | priority
--------------------------------------+----------------+---------+--------+----------
 7f25ad57-4a38-4585-83e5-edf4ef791f5e | user-admin-001 | email   | sent   |        1
 f7ca480f-d72c-438b-98ea-a94a292da077 | user-admin-001 | in-app  | sent   |        1
 61ddd842-78e1-47e3-9dcc-cd0d10c8a330 | user-admin-002 | email   | sent   |        1
 b19a34ba-0257-483d-8f03-c08df79bfbc1 | user-admin-002 | sms     | sent   |        1
 7ddf46fd-a325-49d2-8440-8217012f796c | user-admin-002 | in-app  | sent   |        1
```

### Delivery Logs Table
```
                log_id                | attempt_number | status  |                    message
--------------------------------------+----------------+---------+----------------------------------------------
 f7b5d839-1fd6-4a71-af9a-61a78d47c487 |              1 | success | [MOCK] Email sent to Alice Admin (admin@...)
 494462cd-a978-4026-9169-67bd26ccf8ce |              1 | success | [MOCK] In-app notification created for Alice...
 91dc0423-a4e4-47c6-a995-819acaa40040 |              1 | success | [MOCK] Email sent to Bob Security (bob@...)
 21c8fdea-eabb-4b78-a39a-0a20666ea69e |              1 | success | [MOCK] SMS sent to Bob Security (+1-555-0101)
 cdd52f57-3f84-4f2b-8aae-01231232884b |              1 | success | [MOCK] In-app notification created for Bob...
```

### Users Table (Cache)
```
    user_id     |            email             |      name      |           roles            |        channels         |   cache_age
----------------+------------------------------+----------------+----------------------------+-------------------------+---------------
 user-admin-001 | admin@widefield-customer.com | Alice Admin    | {admin,security_officer}   | {email,in-app}          | 00:00:05.123
 user-admin-002 | bob.security@widefield-cust... | Bob Security | {admin,security_officer}   | {email,sms,in-app}      | 00:00:05.123
```

**Note:** Cache age shows how long ago the data was fetched from User Service. Fresh cache (< 5 minutes) prevents unnecessary API calls.

---

## Clean Up

### Stop Services
```bash
make down
```

### Remove All Data (Fresh Start)
```bash
make clean
```

This removes Docker volumes (database data, Kafka logs).

---

## Status Indicators

### ✅ Success Indicators

- Kafka consumer logs show "✓ Event validated"
- Orchestrator logs show all steps completed
- Mock channel logs show simulated delivery
- Database queries return expected records
- All notifications have `status='sent'`
- All delivery logs have `status='success'`

### ❌ Failure Indicators

- "Failed to parse event JSON" in logs
- Database connection errors
- Empty database tables after sending events
- Consumer group lag increasing
- Error messages in orchestrator logs

---

## Next Steps

After verifying MVP functionality:

1. **Review Architecture:** See `docs/MVP_ARCHITECTURE.md`
2. **Production Planning:** See `docs/FUTURE_ENHANCEMENTS.md`
3. **Code Review:** Examine `internal/` directory structure

---

**Status:** ✅ MVP Testing Complete
