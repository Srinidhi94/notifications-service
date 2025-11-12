#!/bin/bash

# Test script for Kafka notification flow
# Sends a properly formatted event to Kafka for end-to-end testing

# Get script directory
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "════════════════════════════════════════════════════════════"
echo "  WideField Notification Service - Kafka Test"
echo "════════════════════════════════════════════════════════════"
echo ""

# Check if Kafka container is running
if ! docker ps | grep -q "notification-kafka"; then
    echo "❌ Kafka container is not running!"
    echo "   Please start services with: make docker-up"
    exit 1
fi

echo "✅ Kafka container is running"
echo ""

# Read test event from JSON file (compress to single line)
if [ ! -f "$SCRIPT_DIR/test-event.json" ]; then
    echo "❌ test-event.json not found in $SCRIPT_DIR!"
    exit 1
fi

# Compress JSON to single line (remove newlines and extra spaces)
TEST_EVENT=$(cat "$SCRIPT_DIR/test-event.json" | jq -c .)

if [ $? -ne 0 ]; then
    echo "❌ Failed to parse test-event.json"
    exit 1
fi

echo "📤 Sending test event to Kafka..."
echo ""
echo "Event Details:"
echo "  Event Type: security.session_hijacked"
echo "  Severity:   CRITICAL"
echo "  Target:     All admins and security officers"
echo ""

# Send event to Kafka (single line JSON)
echo "$TEST_EVENT" | docker exec -i notification-kafka kafka-console-producer \
    --broker-list kafka:9092 \
    --topic notification-events 2>/dev/null

if [ $? -eq 0 ]; then
    echo "✅ Event sent successfully!"
else
    echo "❌ Failed to send event"
    exit 1
fi

echo ""
echo "════════════════════════════════════════════════════════════"
echo "Expected Processing Flow:"
echo "════════════════════════════════════════════════════════════"
echo ""
echo "1. ✓ Kafka Consumer receives event"
echo "2. ✓ Orchestrator fetches 2-3 admin users (mocked)"
echo "3. ✓ Template Service renders content per channel (mocked)"
echo "4. ✓ Notifications created for each user × channel"
echo "5. ✓ Mock delivery via email/SMS/in-app"
echo "6. ✓ Delivery logs recorded"
echo ""
echo "════════════════════════════════════════════════════════════"
echo "Verification Commands:"
echo "════════════════════════════════════════════════════════════"
echo ""
echo "View application logs:"
echo "  docker-compose logs -f notification-service"
echo ""
echo "Check events table:"
echo "  docker exec -it notification-postgres psql -U postgres -d notifications \\"
echo "    -c \"SELECT event_id, event_type, severity FROM events;\""
echo ""
echo "Check notifications table:"
echo "  docker exec -it notification-postgres psql -U postgres -d notifications \\"
echo "    -c \"SELECT notification_id, user_id, channel, status FROM notifications;\""
echo ""
echo "Check delivery logs:"
echo "  docker exec -it notification-postgres psql -U postgres -d notifications \\"
echo "    -c \"SELECT message FROM delivery_logs;\""
echo ""
echo "════════════════════════════════════════════════════════════"
