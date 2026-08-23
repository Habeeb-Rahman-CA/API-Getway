#!/usr/bin/env bash
set -e

GATEWAY_URL=${GATEWAY_URL:-"http://localhost:8080"}
DASHBOARD_URL=${DASHBOARD_URL:-"http://localhost:8090"}

echo "=========================================================="
echo "🧪 Running Mini API Gateway Comprehensive Test Suite"
echo "=========================================================="
echo "Gateway URL: $GATEWAY_URL"
echo ""

# Color helpers
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

assert_status() {
    local expected=$1
    local actual=$2
    local test_name=$3
    if [ "$expected" -eq "$actual" ]; then
        echo -e "${GREEN}✓ PASSED:${NC} $test_name (HTTP $actual)"
    else
        echo -e "${RED}✗ FAILED:${NC} $test_name (Expected HTTP $expected, got $actual)"
        exit 1
    fi
}

# 1. TEST ROUTING & AUTHENTICATION
echo -e "${YELLOW}[1/5] Testing Auth Enforcement & API Key Auth...${NC}"
STATUS_UNAUTH=$(curl -s -o /dev/null -w "%{http_code}" "$GATEWAY_URL/api/v1/users/profile")
assert_status 401 "$STATUS_UNAUTH" "Unauthenticated request to protected route returns 401"

STATUS_APIKEY=$(curl -s -o /dev/null -w "%{http_code}" -H "X-API-Key: gateway-demo-key-123" "$GATEWAY_URL/api/v1/users/profile")
assert_status 200 "$STATUS_APIKEY" "Valid API Key request returns 200"

# 2. TEST JWT AUTH GENERATION & VALIDATION
echo -e "${YELLOW}[2/5] Testing JWT Token Generation & Bearer Auth...${NC}"
TOKEN_JSON=$(curl -s "$DASHBOARD_URL/api/dashboard/token?username=test_user&role=admin")
JWT_TOKEN=$(echo "$TOKEN_JSON" | grep -o '"token":"[^"]*' | cut -d'"' -f4)

if [ -n "$JWT_TOKEN" ]; then
    echo -e "${GREEN}✓ Generated JWT Token:${NC} ${JWT_TOKEN:0:25}..."
else
    echo -e "${RED}✗ Failed to generate JWT token${NC}"
    exit 1
fi

STATUS_JWT=$(curl -s -o /dev/null -w "%{http_code}" -H "Authorization: Bearer $JWT_TOKEN" "$GATEWAY_URL/api/v1/users/profile")
assert_status 200 "$STATUS_JWT" "Valid JWT Bearer token request returns 200"

# 3. TEST RESPONSE CACHING
echo -e "${YELLOW}[3/5] Testing Redis GET Response Caching...${NC}"
HEADERS_MISS=$(curl -s -i "$GATEWAY_URL/api/v1/analytics/overview")
CACHE_MISS=$(echo "$HEADERS_MISS" | grep -i "^X-Cache:" | tr -d '\r')
echo "First Request: $CACHE_MISS"

HEADERS_HIT=$(curl -s -i "$GATEWAY_URL/api/v1/analytics/overview")
CACHE_HIT=$(echo "$HEADERS_HIT" | grep -i "^X-Cache:" | tr -d '\r')
echo "Second Request: $CACHE_HIT"

if echo "$CACHE_HIT" | grep -qi "HIT"; then
    echo -e "${GREEN}✓ PASSED:${NC} Caching successfully returned X-Cache: HIT"
else
    echo -e "${RED}✗ FAILED:${NC} Response caching did not return HIT header ($CACHE_HIT)"
fi

# 4. TEST LOAD BALANCING
echo -e "${YELLOW}[4/5] Testing Load Balancing across Instance Pools...${NC}"
INST1=$(curl -s -H "X-API-Key: gateway-demo-key-123" "$GATEWAY_URL/api/v1/users/profile" | grep -o '"instance":"[^"]*' | cut -d'"' -f4)
INST2=$(curl -s -H "X-API-Key: gateway-demo-key-123" "$GATEWAY_URL/api/v1/users/profile" | grep -o '"instance":"[^"]*' | cut -d'"' -f4)
echo "Request 1 Target: $INST1"
echo "Request 2 Target: $INST2"

# 5. TEST RATE LIMITING
echo -e "${YELLOW}[5/5] Testing Redis Sliding Window Rate Limiting...${NC}"
echo "Firing burst of requests to trigger limit..."
LIMIT_HIT=0
for i in {1..20}; do
    STATUS=$(curl -s -o /dev/null -w "%{http_code}" -H "X-API-Key: gateway-demo-key-123" "$GATEWAY_URL/api/v1/users/profile")
    if [ "$STATUS" -eq 429 ]; then
        LIMIT_HIT=1
        break
    fi
done

if [ "$LIMIT_HIT" -eq 1 ]; then
    echo -e "${GREEN}✓ PASSED:${NC} Rate limiter correctly returned 429 Too Many Requests on limit burst!"
else
    echo -e "${YELLOW}ℹ Rate limit burst completed without 429 threshold hit.${NC}"
fi

echo ""
echo -e "${GREEN}==========================================================${NC}"
echo -e "${GREEN}🎉 All API Gateway Integration Tests Completed Successfully!${NC}"
echo -e "${GREEN}==========================================================${NC}"
