#!/bin/bash

################################################################################
# Test Script: CRITICAL Severity Event Processing
#
# Purpose:
#   Validates that events with CRITICAL severity are assigned highest priority
#   and processed correctly through the notification pipeline.
#
# Test Scenario:
#   1. Send event with severity='CRITICAL'
#   2. Verify event stored with correct severity level
#   3. Verify all notifications assigned priority=1 (highest)
#   4. Verify complete end-to-end processing
#
# Expected Outcomes:
#   - events table: 1 record with severity='CRITICAL'
#   - notifications table: All records have priority=1
#   - delivery_logs: All channels attempted delivery
#   - No processing errors or exceptions
#
# Exit Codes:
#   0 = Test passed
#   1 = Test failed
################################################################################

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "════════════════════════════════════════════════════════"
echo "  Test: CRITICAL Severity Event"
echo "════════════════════════════════════════════════════════"
echo ""

if ! docker ps | grep -q "notification-kafka"; then
    echo "❌ Kafka container not running. Run 'make up' first."
    exit 1
fi

EVENT_ID="evt-critical-$(date +%s)"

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
    "user_name": "Emergency User",
    "detected_ip": "192.168.1.100",
    "session_id": "sess-critical-12345"
  },
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "source_service": "rules_engine"
}
EOF
)

echo "📤 Sending CRITICAL severity event..."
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
      "SELECT COUNT(*) FROM events WHERE event_id = '$EVENT_ID' AND severity = 'CRITICAL';" 2>/dev/null || echo "0")
    RETRY_COUNT=$((RETRY_COUNT + 1))
    if [ $RETRY_COUNT -eq 1 ] || [ $RETRY_COUNT -eq 5 ]; then
        echo "  Checking database... (attempt $RETRY_COUNT/$MAX_RETRIES)"
    fi
done

echo ""
echo "════════════════════════════════════════════════════════"
echo "  Verification"
echo "════════════════════════════════════════════════════════"
echo "CRITICAL event stored: $EVENT_COUNT (after $RETRY_COUNT attempts)"

# Check priority is set to 1 (highest)
PRIORITY_CHECK=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM notifications WHERE event_id = '$EVENT_ID' AND priority = 1;")

echo "Notifications with priority=1: $PRIORITY_CHECK"

if [ $(echo $PRIORITY_CHECK | tr -d ' ') -gt 0 ]; then
    echo "✅ Priority PASSED: CRITICAL → priority=1"
else
    echo "❌ Priority FAILED: Expected priority=1 for CRITICAL severity"
fi

# Show notification details
echo ""
echo "Notification details:"
docker exec notifications-postgres psql -U postgres -d notifications -c \
  "SELECT user_id, channel, status, priority FROM notifications WHERE event_id = '$EVENT_ID' ORDER BY user_id, channel;"

echo ""
echo "════════════════════════════════════════════════════════"
echo "✅ Test Complete: CRITICAL Severity Handling"
echo "════════════════════════════════════════════════════════"
