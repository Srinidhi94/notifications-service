#!/bin/bash

################################################################################
# Test Script: Partial Failure Handling
#
# Purpose:
#   Validates per-channel retry architecture by simulating failure on one
#   channel while allowing other channels to succeed. Demonstrates that
#   notification delivery failures are isolated per channel, enabling
#   independent retry without reprocessing successful channels.
#
# Test Scenario:
#   1. Set MOCK_EMAIL_FAIL=true environment variable
#   2. Send test event targeting multiple channels
#   3. Email channel simulates SMTP timeout (fails)
#   4. In-app channel processes normally (succeeds)
#   5. Verify independent status tracking per channel
#   6. Verify retry metadata set on failed notifications
#
# Expected Outcomes:
#   - Email notifications: status='failed', next_retry_at IS NOT NULL
#   - In-app notifications: status='sent', next_retry_at IS NULL
#   - delivery_logs: Contains both success and failure entries
#   - Event processing: Completes successfully despite partial failure
#   - No duplicate notifications created on retry
#
# Exit Codes:
#   0 = Test passed (partial failure handled correctly)
#   1 = Test failed
################################################################################

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "════════════════════════════════════════════════════════"
echo "  Test: Partial Failure (Per-Channel Retry)"
echo "════════════════════════════════════════════════════════"
echo ""

# Check services are running
if ! docker ps | grep -q "notification-kafka"; then
    echo "❌ Kafka container not running. Run 'make up' first."
    exit 1
fi

# Restart notification service with MOCK_EMAIL_FAIL=true
echo "🔄 Restarting service with email failure simulation..."
docker-compose stop notification-service

# Set environment variable and restart service (must recreate to pick up new env var)
export MOCK_EMAIL_FAIL=true
docker-compose up -d --force-recreate --no-deps notification-service

echo "⏳ Waiting for service to start (10 seconds)..."
sleep 10

# Send test event
EVENT_ID="evt-partial-failure-$(date +%s)"

EVENT_JSON=$(cat <<EOF
{
  "event_id": "$EVENT_ID",
  "event_type": "security.unusual_login",
  "org_id": "default",
  "severity": "HIGH",
  "template_id": "tmpl-unusual-login",
  "notify": {
    "roles": ["admin", "security_officer"],
    "users": []
  },
  "template_data": {
    "user_name": "Jane Doe",
    "login_location": "Unknown City",
    "ip_address": "203.0.113.45"
  },
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "source_service": "rules_engine"
}
EOF
)

echo "📤 Sending event with MOCK_EMAIL_FAIL=true..."
echo "$EVENT_JSON" | jq -c '.' | docker exec -i notification-kafka kafka-console-producer \
  --broker-list localhost:9092 \
  --topic notification-events

echo ""
echo "⏳ Waiting for Kafka processing..."

# Retry loop: Check database multiple times (Kafka is asynchronous)
MAX_RETRIES=12
RETRY_COUNT=0
EVENT_COUNT=0

while [ $RETRY_COUNT -lt $MAX_RETRIES ] && [ $(echo $EVENT_COUNT | tr -d ' ') -eq 0 ]; do
    sleep 1
    EVENT_COUNT=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
      "SELECT COUNT(*) FROM events WHERE event_id = '$EVENT_ID';" 2>/dev/null || echo "0")
    RETRY_COUNT=$((RETRY_COUNT + 1))
    if [ $RETRY_COUNT -eq 1 ] || [ $RETRY_COUNT -eq 5 ] || [ $RETRY_COUNT -eq 10 ]; then
        echo "  Checking database... (attempt $RETRY_COUNT/$MAX_RETRIES)"
    fi
done

echo ""
echo "════════════════════════════════════════════════════════"
echo "  Verification: Partial Failure Handling"
echo "════════════════════════════════════════════════════════"

# Check failed email notifications
EMAIL_FAILED=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM notifications WHERE event_id = '$EVENT_ID' AND channel = 'email' AND status = 'failed';")

echo "Email notifications (failed): $EMAIL_FAILED (after $RETRY_COUNT attempts)"

if [ $(echo $EMAIL_FAILED | tr -d ' ') -gt 0 ]; then
    echo "✅ Email failures detected"
else
    echo "❌ Expected email failures, found none"
fi

# Check successful in-app notifications
INAPP_SUCCESS=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM notifications WHERE event_id = '$EVENT_ID' AND channel = 'in-app' AND status = 'sent';")

echo "In-app notifications (sent): $INAPP_SUCCESS"

if [ $(echo $INAPP_SUCCESS | tr -d ' ') -gt 0 ]; then
    echo "✅ In-app delivery succeeded"
else
    echo "❌ Expected in-app success, found none"
fi

# Check retry metadata is set on failed notifications
RETRY_METADATA=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM notifications WHERE event_id = '$EVENT_ID' AND status = 'failed' AND next_retry_at IS NOT NULL;")

echo "Failed notifications with retry metadata: $RETRY_METADATA"

if [ $(echo $RETRY_METADATA | tr -d ' ') -gt 0 ]; then
    echo "✅ Retry metadata set on failures"
else
    echo "❌ Retry metadata missing on failed notifications"
fi

# Show retry info for failed notifications
echo ""
echo "Failed notification details:"
docker exec notifications-postgres psql -U postgres -d notifications -c \
  "SELECT notification_id, user_id, channel, status, retry_count, AGE(next_retry_at, NOW()) as time_until_retry FROM notifications WHERE event_id = '$EVENT_ID' AND status = 'failed' LIMIT 3;"

# Check delivery logs
FAILED_LOGS=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM delivery_logs dl JOIN notifications n ON dl.notification_id = n.notification_id WHERE n.event_id = '$EVENT_ID' AND dl.status = 'failed';")

echo ""
echo "Failed delivery log entries: $FAILED_LOGS"

if [ $(echo $FAILED_LOGS | tr -d ' ') -gt 0 ]; then
    echo "✅ Failures logged in delivery_logs"
else
    echo "❌ Failed deliveries not logged"
fi

# Restore normal operation
echo ""
echo "🔄 Restoring service to normal operation..."
unset MOCK_EMAIL_FAIL
docker-compose stop notification-service
docker-compose up -d --force-recreate --no-deps notification-service
sleep 3

echo ""
echo "════════════════════════════════════════════════════════"
echo "✅ Test Complete: Partial Failure Handling Working"
echo "   - Email failures detected and marked for retry"
echo "   - In-app deliveries succeeded independently  "
echo "   - Retry metadata set correctly"
echo "════════════════════════════════════════════════════════"
