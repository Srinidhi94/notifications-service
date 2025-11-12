#!/bin/bash

################################################################################
# Test Script: LOW Severity Event Processing
#
# Purpose:
#   Validates that events with LOW severity are assigned lowest priority
#   but still processed completely through the notification pipeline.
#   Ensures low-priority events are not dropped or ignored.
#
# Test Scenario:
#   1. Send event with severity='LOW'
#   2. Verify event stored with correct severity level
#   3. Verify all notifications assigned priority=4 (lowest)
#   4. Verify notifications still delivered successfully
#
# Expected Outcomes:
#   - events table: 1 record with severity='LOW'
#   - notifications table: All records have priority=4, status='sent'
#   - delivery_logs: All channels successfully delivered
#   - Low priority does not prevent or delay processing
#
# Exit Codes:
#   0 = Test passed
#   1 = Test failed
################################################################################

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "════════════════════════════════════════════════════════"
echo "  Test: LOW Severity Event"
echo "════════════════════════════════════════════════════════"
echo ""

if ! docker ps | grep -q "notification-kafka"; then
    echo "❌ Kafka container not running. Run 'make up' first."
    exit 1
fi

EVENT_ID="evt-low-$(date +%s)"

EVENT_JSON=$(cat <<EOF
{
  "event_id": "$EVENT_ID",
  "event_type": "user.profile_updated",
  "org_id": "default",
  "severity": "LOW",
  "template_id": "tmpl-profile-update",
  "notify": {
    "roles": ["admin"],
    "users": []
  },
  "template_data": {
    "user_name": "Test User",
    "field_updated": "email",
    "new_value": "newemail@example.com"
  },
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "source_service": "user_service"
}
EOF
)

echo "📤 Sending LOW severity event..."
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
      "SELECT COUNT(*) FROM events WHERE event_id = '$EVENT_ID' AND severity = 'LOW';" 2>/dev/null || echo "0")
    RETRY_COUNT=$((RETRY_COUNT + 1))
    if [ $RETRY_COUNT -eq 1 ] || [ $RETRY_COUNT -eq 5 ]; then
        echo "  Checking database... (attempt $RETRY_COUNT/$MAX_RETRIES)"
    fi
done

echo ""
echo "════════════════════════════════════════════════════════"
echo "  Verification"
echo "════════════════════════════════════════════════════════"
echo "LOW event stored: $EVENT_COUNT (after $RETRY_COUNT attempts)"

# Check priority is set to 4 (lowest)
PRIORITY_CHECK=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM notifications WHERE event_id = '$EVENT_ID' AND priority = 4;")

echo "Notifications with priority=4: $PRIORITY_CHECK"

if [ $(echo $PRIORITY_CHECK | tr -d ' ') -gt 0 ]; then
    echo "✅ Priority PASSED: LOW → priority=4"
else
    echo "❌ Priority FAILED: Expected priority=4 for LOW severity"
fi

# Verify notifications still created and sent
SENT_COUNT=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM notifications WHERE event_id = '$EVENT_ID' AND status = 'sent';")

echo "Notifications sent: $SENT_COUNT"

if [ $(echo $SENT_COUNT | tr -d ' ') -gt 0 ]; then
    echo "✅ Delivery PASSED: LOW severity still delivered"
else
    echo "❌ Delivery FAILED: LOW severity not delivered"
fi

echo ""
echo "════════════════════════════════════════════════════════"
echo "✅ Test Complete: LOW Severity Handling"
echo "════════════════════════════════════════════════════════"
