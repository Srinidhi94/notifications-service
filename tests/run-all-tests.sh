#!/bin/bash

# Run all test scenarios for concurrent delivery and reliability features

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "════════════════════════════════════════════════════════"
echo "  Comprehensive Test Suite"
echo "  Concurrent Delivery & Reliability Features"
echo "════════════════════════════════════════════════════════"
echo ""

# Check services are running
if ! docker ps | grep -q "notification-kafka"; then
    echo "❌ Services not running. Starting services..."
    cd "$SCRIPT_DIR/.."
    make up
    echo "⏳ Waiting for services to be ready (10 seconds)..."
    sleep 10
fi

PASSED=0
FAILED=0

# Test 1: CRITICAL Severity
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 1: CRITICAL Severity Event"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
if bash "$SCRIPT_DIR/test-critical.sh"; then
    PASSED=$((PASSED + 1))
    echo "✅ Test 1 PASSED"
else
    FAILED=$((FAILED + 1))
    echo "❌ Test 1 FAILED"
fi

sleep 2

# Test 2: LOW Severity
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 2: LOW Severity Event"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
if bash "$SCRIPT_DIR/test-low-severity.sh"; then
    PASSED=$((PASSED + 1))
    echo "✅ Test 2 PASSED"
else
    FAILED=$((FAILED + 1))
    echo "❌ Test 2 FAILED"
fi

sleep 2

# Test 3: Idempotency (Duplicate Events)
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 3: Idempotency (Duplicate Event Handling)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
if bash "$SCRIPT_DIR/test-duplicate.sh"; then
    PASSED=$((PASSED + 1))
    echo "✅ Test 3 PASSED"
else
    FAILED=$((FAILED + 1))
    echo "❌ Test 3 FAILED"
fi

sleep 2

# Test 4: Partial Failure (Per-Channel Retry)
echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 4: Partial Failure (Per-Channel Retry)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
if bash "$SCRIPT_DIR/test-partial-failure.sh"; then
    PASSED=$((PASSED + 1))
    echo "✅ Test 4 PASSED"
else
    FAILED=$((FAILED + 1))
    echo "❌ Test 4 FAILED"
fi

# Summary
echo ""
echo "════════════════════════════════════════════════════════"
echo "  Test Summary"
echo "════════════════════════════════════════════════════════"
echo "Total Tests: $((PASSED + FAILED))"
echo "Passed: $PASSED"
echo "Failed: $FAILED"
echo ""

if [ $FAILED -eq 0 ]; then
    echo "✅ ALL TESTS PASSED!"
    echo "════════════════════════════════════════════════════════"
    exit 0
else
    echo "❌ SOME TESTS FAILED"
    echo "════════════════════════════════════════════════════════"
    exit 1
fi
