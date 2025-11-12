#!/bin/bash

# Test: LOW severity event processing
# Expected: Priority=4, still processed correctly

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
echo "⏳ Waiting for processing (3 seconds)..."
sleep 3

echo ""
echo "════════════════════════════════════════════════════════"
echo "  Verification"
echo "════════════════════════════════════════════════════════"

# Verify event stored
EVENT_COUNT=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM events WHERE event_id = '$EVENT_ID' AND severity = 'LOW';")

echo "LOW event stored: $EVENT_COUNT"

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
