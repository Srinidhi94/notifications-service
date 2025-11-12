#!/bin/bash

# Test: CRITICAL severity event processing
# Expected: Priority=1, immediate processing, all notifications created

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
echo "⏳ Waiting for processing (3 seconds)..."
sleep 3

echo ""
echo "════════════════════════════════════════════════════════"
echo "  Verification"
echo "════════════════════════════════════════════════════════"

# Verify event stored
EVENT_COUNT=$(docker exec notifications-postgres psql -U postgres -d notifications -t -c \
  "SELECT COUNT(*) FROM events WHERE event_id = '$EVENT_ID' AND severity = 'CRITICAL';")

echo "CRITICAL event stored: $EVENT_COUNT"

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
