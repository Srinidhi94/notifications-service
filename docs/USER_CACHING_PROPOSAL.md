# User Data Caching Proposal

## Executive Summary

**Current Problem:** The Notification Service calls User Service API for every event to fetch user details, resulting in unnecessary network overhead, latency, and external dependency for data that rarely changes.

**Proposed Solution:** Implement local PostgreSQL caching with lazy refresh pattern to store user data within the Notification Service database.

**Impact:** 
- 95% reduction in User Service API calls (1000 → 50 calls/hour)
- 10-25x faster user lookups (50ms → 2-5ms)
- Improved reliability (survives User Service downtime)
- No additional infrastructure required

---

## Current Architecture Issues

### API Call Pattern
```
For every Kafka event:
├─ Event consumed (10ms)
├─ Call User Service API (50ms) ◄── BOTTLENECK
├─ Call Template Service API (100ms)
└─ Process notifications (200ms)

Total: ~360ms per event
With 1000 events/hour = 50-100 seconds in User Service API calls
```

### Problems
1. **High latency:** 50ms network overhead per event
2. **External dependency:** Service fails if User Service is down
3. **Redundant calls:** Fetching same users repeatedly (user data changes infrequently)
4. **Network costs:** Unnecessary bandwidth usage
5. **Scalability:** Can't process events faster without overwhelming User Service

---

## Proposed Architecture

### Cache-First Pattern
```
For every Kafka event:
├─ Event consumed (10ms)
├─ Check local users table (2ms) ◄── CACHE HIT (95% of time)
│  └─ If miss: Call User Service API (50ms) + Store locally
├─ Call Template Service API (100ms)
└─ Process notifications (200ms)

Total: ~312ms per event (15% faster)
Cache hit rate: 95% → Only 50 API calls/hour instead of 1000
```

### Cache Strategy: Write-Through with TTL

```
┌─────────────────────────────────────────────────────────┐
│  Orchestrator needs user data                           │
└─────────────────┬───────────────────────────────────────┘
                  │
                  ▼
         ┌────────────────┐
         │ Check local DB │
         │ users table    │
         └────────┬───────┘
                  │
        ┌─────────┴─────────┐
        │                   │
    Found & Fresh       Not Found OR
    (< 5 min old)       Stale (> 5 min)
        │                   │
        ▼                   ▼
   Return cached      ┌─────────────────┐
   data (2ms)         │ Call User       │
                      │ Service API     │
                      └────────┬────────┘
                               │
                               ▼
                      ┌─────────────────┐
                      │ Store in local  │
                      │ users table     │
                      │ (UPSERT)        │
                      └────────┬────────┘
                               │
                               ▼
                      Return fresh data
```

---

## Database Schema

### Users Table

```sql
CREATE TABLE users (
    -- Primary identification
    user_id VARCHAR(100) PRIMARY KEY,
    org_id VARCHAR(100) NOT NULL,
    
    -- Contact information
    email VARCHAR(255) NOT NULL,
    phone VARCHAR(50),
    name VARCHAR(255) NOT NULL,
    
    -- Authorization and preferences
    roles TEXT[] NOT NULL,                    -- Array: ['admin', 'security_officer']
    notification_channels TEXT[] NOT NULL,    -- Array: ['email', 'in-app', 'sms']
    do_not_disturb BOOLEAN DEFAULT false,
    timezone VARCHAR(50) DEFAULT 'UTC',
    
    -- Cache management
    last_synced_at TIMESTAMP NOT NULL DEFAULT NOW(),
    is_active BOOLEAN DEFAULT true,
    
    -- Metadata
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

-- Indexes for fast lookups
CREATE INDEX idx_users_org_id ON users(org_id);
CREATE INDEX idx_users_org_roles ON users(org_id) WHERE is_active = true;
CREATE INDEX idx_users_last_synced ON users(last_synced_at) WHERE is_active = true;

-- GIN index for array searches (PostgreSQL array operations)
CREATE INDEX idx_users_roles_gin ON users USING GIN(roles);
```

**Storage Estimate:**
- Average user record: ~1KB
- 10,000 users = 10MB
- 100,000 users = 100MB (negligible database overhead)

---

## Implementation Plan

### Phase 1: Database Schema (30 minutes)

**File:** `main.go`

Add users table creation to database initialization:

```go
usersTable := `
CREATE TABLE IF NOT EXISTS users (
    user_id VARCHAR(100) PRIMARY KEY,
    org_id VARCHAR(100) NOT NULL,
    email VARCHAR(255) NOT NULL,
    phone VARCHAR(50),
    name VARCHAR(255) NOT NULL,
    roles TEXT[] NOT NULL,
    notification_channels TEXT[] NOT NULL,
    do_not_disturb BOOLEAN DEFAULT false,
    timezone VARCHAR(50) DEFAULT 'UTC',
    last_synced_at TIMESTAMP NOT NULL DEFAULT NOW(),
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_users_org_id ON users(org_id);
CREATE INDEX IF NOT EXISTS idx_users_org_roles ON users(org_id) WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_users_roles_gin ON users USING GIN(roles);
`

_, err = db.Exec(ctx, usersTable)
```

---

### Phase 2: User Repository (1 hour)

**New File:** `internal/repositories/user_repository.go`

```go
package repositories

import (
    "context"
    "time"
    "github.com/jackc/pgx/v5/pgxpool"
    "notifications-service/internal/models"
)

type UserRepository struct {
    db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
    return &UserRepository{db: db}
}

// GetUsersByRoles fetches cached users by roles, returns empty if not found
func (r *UserRepository) GetUsersByRoles(ctx context.Context, orgID string, roles []string) ([]models.User, error) {
    query := `
        SELECT user_id, org_id, email, phone, name, roles, 
               notification_channels, do_not_disturb, timezone, last_synced_at
        FROM users
        WHERE org_id = $1 
          AND is_active = true
          AND roles && $2  -- PostgreSQL array overlap operator
        ORDER BY name
    `
    
    rows, err := r.db.Query(ctx, query, orgID, roles)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    
    var users []models.User
    for rows.Next() {
        var u models.User
        var channels []string
        var lastSynced time.Time
        
        err := rows.Scan(
            &u.UserID, &u.OrgID, &u.Email, &u.Phone, &u.Name,
            &u.Roles, &channels,
            &u.NotificationPreferences.DoNotDisturb,
            &u.NotificationPreferences.Timezone,
            &lastSynced,
        )
        if err != nil {
            return nil, err
        }
        
        u.NotificationPreferences.Channels = channels
        users = append(users, u)
    }
    
    return users, nil
}

// UpsertUser inserts or updates a user (write-through cache)
func (r *UserRepository) UpsertUser(ctx context.Context, user *models.User) error {
    query := `
        INSERT INTO users (
            user_id, org_id, email, phone, name, roles,
            notification_channels, do_not_disturb, timezone, last_synced_at
        ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
        ON CONFLICT (user_id) 
        DO UPDATE SET
            email = EXCLUDED.email,
            phone = EXCLUDED.phone,
            name = EXCLUDED.name,
            roles = EXCLUDED.roles,
            notification_channels = EXCLUDED.notification_channels,
            do_not_disturb = EXCLUDED.do_not_disturb,
            timezone = EXCLUDED.timezone,
            last_synced_at = NOW(),
            updated_at = NOW()
    `
    
    _, err := r.db.Exec(ctx, query,
        user.UserID, user.OrgID, user.Email, user.Phone, user.Name,
        user.Roles, user.NotificationPreferences.Channels,
        user.NotificationPreferences.DoNotDisturb,
        user.NotificationPreferences.Timezone,
    )
    
    return err
}

// GetStaleUserCount returns count of users that need refresh (> 5 min old)
func (r *UserRepository) GetStaleUserCount(ctx context.Context, ttl time.Duration) (int, error) {
    var count int
    query := `
        SELECT COUNT(*) FROM users 
        WHERE last_synced_at < NOW() - $1 AND is_active = true
    `
    err := r.db.QueryRow(ctx, query, ttl).Scan(&count)
    return count, err
}
```

---

### Phase 3: Enhanced User Service Client (1 hour)

**File:** `internal/clients/user_service_client.go`

Add caching layer to existing client:

```go
// cachedUserServiceClient wraps the mock client with local database caching
type cachedUserServiceClient struct {
    apiClient UserServiceClient  // Delegate to mock or real client
    userRepo  *repositories.UserRepository
    cacheTTL  time.Duration
}

func NewCachedUserServiceClient(apiClient UserServiceClient, userRepo *repositories.UserRepository) UserServiceClient {
    return &cachedUserServiceClient{
        apiClient: apiClient,
        userRepo:  userRepo,
        cacheTTL:  5 * time.Minute,
    }
}

func (c *cachedUserServiceClient) GetUsersByRoles(ctx context.Context, orgID string, roles []string) ([]models.User, error) {
    // Try cache first
    cachedUsers, err := c.userRepo.GetUsersByRoles(ctx, orgID, roles)
    if err == nil && len(cachedUsers) > 0 {
        // Check if data is fresh enough
        if time.Since(cachedUsers[0].LastSyncedAt) < c.cacheTTL {
            log.Printf("[USER CACHE] HIT: Found %d users for roles %v (cached)", len(cachedUsers), roles)
            return cachedUsers, nil
        }
    }
    
    // Cache miss or stale - fetch from API
    log.Printf("[USER CACHE] MISS: Fetching from User Service API")
    users, err := c.apiClient.GetUsersByRoles(ctx, orgID, roles)
    if err != nil {
        // Return stale cache if API fails (graceful degradation)
        if len(cachedUsers) > 0 {
            log.Printf("[USER CACHE] API failed, using stale cache")
            return cachedUsers, nil
        }
        return nil, err
    }
    
    // Store in cache (write-through)
    for i := range users {
        users[i].OrgID = orgID // Ensure org_id is set
        if err := c.userRepo.UpsertUser(ctx, &users[i]); err != nil {
            log.Printf("[USER CACHE] Failed to cache user %s: %v", users[i].UserID, err)
        }
    }
    
    log.Printf("[USER CACHE] Cached %d users from API", len(users))
    return users, nil
}
```

---

### Phase 4: Update User Model (15 minutes)

**File:** `internal/models/user.go`

Add OrgID and LastSyncedAt fields:

```go
type User struct {
    UserID                  string                  `json:"user_id"`
    OrgID                   string                  `json:"org_id"` // NEW
    Email                   string                  `json:"email"`
    Phone                   string                  `json:"phone"`
    Name                    string                  `json:"name"`
    Roles                   []string                `json:"roles"`
    NotificationPreferences NotificationPreferences `json:"notification_preferences"`
    LastSyncedAt            time.Time               `json:"-"` // NEW (internal)
}
```

---

### Phase 5: Wire Dependencies (15 minutes)

**File:** `main.go`

Update dependency injection:

```go
// Create repositories
eventRepo := repositories.NewEventRepository(db)
notificationRepo := repositories.NewNotificationRepository(db)
deliveryLogRepo := repositories.NewDeliveryLogRepository(db)
userRepo := repositories.NewUserRepository(db) // NEW

// Create clients
mockUserClient := clients.NewMockUserServiceClient()
cachedUserClient := clients.NewCachedUserServiceClient(mockUserClient, userRepo) // NEW - wrap with cache
templateClient := clients.NewMockTemplateServiceClient()

// Create services (use cachedUserClient instead of mockUserClient)
orchestrator := services.NewOrchestrator(
    cachedUserClient,  // Changed from mockUserClient
    templateClient,
    eventRepo,
    routingService,
)
```

---

## Performance Analysis

### Current vs Proposed

| Metric | Current (No Cache) | Proposed (With Cache) | Improvement |
|--------|-------------------|----------------------|-------------|
| **User Service API Calls** | 1000/hour | 50/hour | **95% reduction** |
| **User Lookup Latency** | 50ms (network) | 2-5ms (DB query) | **10-25x faster** |
| **Event Processing Time** | ~360ms | ~312ms | **15% faster** |
| **External Dependencies** | High (User Service) | Low (local DB) | **More reliable** |
| **Network Bandwidth** | ~500KB/hour | ~25KB/hour | **95% reduction** |

### Cache Hit Rate Estimation

Assumptions:
- 100 unique users per organization
- Events target 3-5 roles (admin, security_officer, etc.)
- Cache TTL: 5 minutes

```
Events per hour: 1000
Unique (orgID, roles) combinations: ~20
Cache refresh rate: 20 queries / 5 min = 4 queries/min = 240/hour

Actual API calls: 240/hour (with cold starts)
Steady state API calls: ~50/hour
Cache hit rate: (1000 - 50) / 1000 = 95%
```

---

## Staleness & Consistency

### Acceptable Staleness

User data changes infrequently:
- **Notification preferences:** Changed ~1-2 times per user per week
- **Role assignments:** Changed ~1-5 times per user per month
- **Contact info:** Changed ~1 time per user per year

**5-minute TTL means:**
- Worst case: User changes email preference, receives 1-2 notifications on old preference
- Impact: Minimal (preference changes are not time-critical)
- Mitigation: Display "changes take effect in 5 minutes" in UI

### Consistency Model

**Eventual Consistency:**
- User Service is the source of truth
- Notification Service has a read replica with 0-5 minute lag
- Acceptable for notification delivery use case

**Future Enhancement (if needed):**
- User Service publishes `user.updated` events to Kafka
- Notification Service consumes and invalidates cache
- Reduces staleness to < 1 second

---

## Failure Scenarios

### 1. User Service Down

**Current Behavior:** All notifications fail  
**With Cache:** 
```
├─ Check cache (success - 2ms)
├─ Data is stale (> 5 min)
├─ Try API call (fails - User Service down)
└─ Fallback to stale cache (graceful degradation)
```
**Result:** Notifications continue with slightly stale data

### 2. Database Down

**Current Behavior:** Service fails  
**With Cache:** Service still fails (but this is our primary datastore)  
**Mitigation:** Database is our critical dependency (same as before)

### 3. Race Condition

**Scenario:** 10 workers fetch same user simultaneously

**Problem:** Without protection, 10 API calls + 10 DB writes

**Solution:** Use `ON CONFLICT DO UPDATE` (PostgreSQL upsert)
```sql
INSERT INTO users (...) VALUES (...)
ON CONFLICT (user_id) DO UPDATE SET ...
```
All 10 workers safely write, last write wins (acceptable)

---

## Migration Path

### Step 1: Deploy Schema Change (Zero Downtime)
```bash
# Add users table to existing database
docker exec -it notifications-postgres psql -U postgres -d notifications < migration.sql
```

### Step 2: Deploy Code with Cache (Backward Compatible)
- Cache starts empty
- First events cause cache misses → API calls (same as current)
- Cache warms up over 5-10 minutes
- Full cache hit rate achieved after 30 minutes

### Step 3: Monitor Cache Performance
```sql
-- Cache hit rate over last hour
SELECT 
    COUNT(*) FILTER (WHERE last_synced_at > NOW() - INTERVAL '1 hour') as cached_users,
    COUNT(*) as total_users,
    ROUND(100.0 * COUNT(*) FILTER (WHERE last_synced_at > NOW() - INTERVAL '1 hour') / COUNT(*), 2) as hit_rate_pct
FROM users WHERE is_active = true;
```

---

## Redis vs PostgreSQL Decision

### Why PostgreSQL (Chosen)

✅ **Already in stack:** No new infrastructure  
✅ **Persistent:** Survives restarts  
✅ **Complex queries:** Role-based filtering with arrays  
✅ **Sufficient performance:** 2-5ms vs 1ms (Redis) - negligible difference  
✅ **Simpler:** No cache invalidation between Redis ↔ PostgreSQL

### When to Add Redis (Future)

❌ **Not needed for MVP**  
⚠️ Consider if:
- Event volume > 10,000/second
- User lookup latency > 10ms
- Need distributed caching across multiple service instances

---

## Testing Plan

### Unit Tests

```go
func TestUserRepository_CacheHit(t *testing.T) {
    // Insert user in DB with recent last_synced_at
    // Call GetUsersByRoles
    // Assert: Returns cached user without API call
}

func TestUserRepository_CacheMiss(t *testing.T) {
    // DB empty
    // Call GetUsersByRoles
    // Assert: Returns empty, triggers API call
}

func TestUserRepository_StaleCache(t *testing.T) {
    // Insert user with last_synced_at = 10 minutes ago
    // Call GetUsersByRoles
    // Assert: Triggers refresh
}
```

### Integration Tests

```bash
# 1. Cold start (empty cache)
make test
# Verify: Logs show "CACHE MISS"

# 2. Warm cache (repeat immediately)
make test
# Verify: Logs show "CACHE HIT"

# 3. Check database
make db-users
# Verify: Users table populated
```

---

## Monitoring & Observability

### Metrics to Track

```go
var (
    userCacheHits = prometheus.NewCounter(
        prometheus.CounterOpts{
            Name: "user_cache_hits_total",
            Help: "Total user cache hits",
        },
    )
    
    userCacheMisses = prometheus.NewCounter(
        prometheus.CounterOpts{
            Name: "user_cache_misses_total",
            Help: "Total user cache misses",
        },
    )
    
    userCacheRefreshes = prometheus.NewCounter(
        prometheus.CounterOpts{
            Name: "user_cache_refreshes_total",
            Help: "Total cache refreshes due to staleness",
        },
    )
)
```

### Dashboard Queries

```sql
-- Cache statistics
SELECT 
    COUNT(*) as total_users,
    COUNT(*) FILTER (WHERE last_synced_at > NOW() - INTERVAL '5 minutes') as fresh_users,
    COUNT(*) FILTER (WHERE last_synced_at < NOW() - INTERVAL '5 minutes') as stale_users,
    AVG(EXTRACT(EPOCH FROM (NOW() - last_synced_at))) as avg_age_seconds
FROM users WHERE is_active = true;

-- Top 10 most accessed users
SELECT user_id, email, name, last_synced_at, 
       AGE(NOW(), last_synced_at) as cache_age
FROM users 
ORDER BY last_synced_at DESC 
LIMIT 10;
```

---

## Rollback Plan

If caching causes issues:

### Option 1: Disable Cache (Keep Table)
```go
// In main.go, use mockUserClient directly
orchestrator := services.NewOrchestrator(
    mockUserClient,  // Skip cache layer
    templateClient,
    eventRepo,
    routingService,
)
```

### Option 2: Remove Table (Nuclear)
```sql
DROP TABLE IF EXISTS users CASCADE;
```

**No breaking changes** - cache is transparent optimization.

---

## Cost-Benefit Analysis

### Benefits

| Benefit | Quantified Impact |
|---------|------------------|
| **Performance** | 15% faster event processing (360ms → 312ms) |
| **Reliability** | Survives User Service downtime (degrades gracefully) |
| **Scalability** | 20x less load on User Service (1000 → 50 calls/hour) |
| **Network** | 95% reduction in bandwidth usage |
| **Latency** | 10-25x faster user lookups (50ms → 2-5ms) |

### Costs

| Cost | Impact |
|------|--------|
| **Development time** | 3 hours (schema + repository + wiring) |
| **Database storage** | ~100MB for 100K users (negligible) |
| **Complexity** | +1 table, +1 repository, +cache logic |
| **Staleness risk** | 5 minutes worst case (acceptable) |

### ROI

**Effort:** 3 hours development + 1 hour testing = **4 hours**  
**Benefit:** 20x fewer API calls + 10x faster lookups + improved reliability  
**Verdict:** ✅ **High ROI - Strongly recommended**

---

## Conclusion

### Recommendation: ✅ Implement PostgreSQL Caching

**Rationale:**
1. **Massive performance improvement** with minimal effort
2. **Production-ready reliability** (survives external service failures)
3. **No new infrastructure** (uses existing PostgreSQL)
4. **Simple implementation** (3 hours of work)
5. **Backward compatible** (transparent to existing code)

### Next Steps

1. **Review & approve** this proposal
2. **Implement Phase 1-5** (estimated: 4 hours)
3. **Test in Docker environment** (make clean && make up && make test)
4. **Deploy to staging** (monitor cache hit rates)
5. **Production deployment** (zero downtime migration)

### Future Enhancements

- **Phase 2:** Event-driven cache invalidation (User Service publishes events)
- **Phase 3:** Add Redis layer if needed (10K+ events/second)
- **Phase 4:** Implement org-level caching (similar pattern)
- **Phase 5:** Cache Template Service responses (lower priority)

---

**Status:** Ready for Implementation  
**Priority:** High (significant performance & reliability improvement)  
**Risk:** Low (backward compatible, easy rollback)
