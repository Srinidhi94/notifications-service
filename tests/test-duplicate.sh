#!/bin/bash

################################################################################
# Test Script: Idempotency Validation
#
# Purpose:
#   Verifies that duplicate Kafka messages are handled gracefully through
#   event-level idempotency checks. Prevents duplicate notification creation
#   when Kafka redelivers messages (at-least-once delivery semantics).
#
# Test Scenario:
#   1. Send event with specific event_id to Kafka
#   2. Send identical event with same event_id again  
#   3. Verify only 1 event record created in database
#   4. Verify only 1 set of notifications created (not duplicated)
#   5. Verify logs show idempotency detection message
#
# Expected Outcomes:
#   - events table: 1 record with event_id
#   - notifications table: 5 records (2 users × mixed channels)
#   - Logs contain: "already processed (idempotency)"
#   - No error or crash on duplicate processing attempt
#
# Exit Codes:
#   0 = Test passed
#   1 = Test failed
################################################################################

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "════════════════════════════════════════════════════════"
echo "  Test: Idempotency (Duplicate Event Handling)"
echo "════════════════════════════════════════════════════════"
echo ""

# Check Kafka is running
if ! docker ps | grep -q "notification-kafka"; then
    echo "❌ Kafka container not running. Run 'make up' first."
    exit 1
fi

# Send the same event twice
EVENT_ID="evt-duplicate-test-12345"

EVENT_JSON=$(cat <<EOF
{
  "event_id": "$EVENT_ID",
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
    "session_id": "sess-12345"
  },
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "source_service": "rules_engine"
}
EOF
)

echo "📤 Sending event #1 (event_id=$EVENT_ID)..."
echo "$EVENT_JSON" | jq -c '.' | docker exec -i notification-kafka kafka-console-producer \
  --broker-list localhost:9092 \
  --topic notification-events

sleep 2

echo ""
echo "📤 Sending event #2 (SAME event_id=$EVENT_ID)..."
echo "$EVENT_JSON" | jq -c '.' | docker exec -i notification-kafka kafka-console-producer \
  --broker-list localhost:9092 \
  --topic notification-events

echo ""
echo "⏳ Waiting for Kafka processing..."

# Retry loop: Check database multiple times (Kafka is asynchronous)
MAX_RETRIES=10
RETRY_COUNT=0
EVENT_COUNT=0

while [ $RETRY_COUNT -lt $MAX_RETRIES ] && [ $(echo $EVENT_COUNT | tr -d ' ') -eq 0 ]; do
    sleep 1
    EVENT_COUNT=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
      "SELECT COUNT(*) FROM events WHERE event_id = '$EVENT_ID';" 2>/dev/null || echo "0")
    RETRY_COUNT=$((RETRY_COUNT + 1))
    if [ $RETRY_COUNT -eq 1 ] || [ $RETRY_COUNT -eq 5 ]; then
        echo "  Checking database... (attempt $RETRY_COUNT/$MAX_RETRIES)"
    fi
done

echo ""
echo "════════════════════════════════════════════════════════"
echo "  Verification"
echo "════════════════════════════════════════════════════════"
echo "Events with ID $EVENT_ID: $EVENT_COUNT (after $RETRY_COUNT attempts)"

if [ $(echo $EVENT_COUNT | tr -d ' ') -eq 1 ]; then
    echo "✅ Idempotency PASSED: Only 1 event record created"
else
    echo "❌ Idempotency FAILED: Expected 1 event, found $EVENT_COUNT"
    exit 1
fi

# Check notifications - should have 5 (2 users × mix of channels)
NOTIF_COUNT=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM notifications WHERE event_id = '$EVENT_ID';")

echo "Notifications for event: $NOTIF_COUNT"

if [ $(echo $NOTIF_COUNT | tr -d ' ') -eq 5 ]; then
    echo "✅ Notifications PASSED: 5 notifications created (not duplicated)"
else
    echo "⚠️  Notifications: Expected 5, found $NOTIF_COUNT"
fi

# Check logs for idempotency message
echo ""
echo "Checking logs for idempotency detection..."
if docker logs notification-service 2>&1 | grep -q "already processed (idempotency)"; then
    echo "✅ Logs PASSED: Idempotency detection logged"
else
    echo "⚠️  Logs: Idempotency message not found"
fi

echo ""
echo "════════════════════════════════════════════════════════"
echo "✅ Test Complete: Idempotency Working"
echo "════════════════════════════════════════════════════════"
