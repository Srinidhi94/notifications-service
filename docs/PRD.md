# Product Requirements Document: Notification Service
## WideField IAM Monitoring Platform

**Version:** 1.0  
**Date:** November 2025  
**Status:** MVP Specification

---

## 1. Executive Summary

The Notification Service is a critical component of the WideField IAM Monitoring Platform that delivers security alerts and operational notifications to end users across multiple channels (email, SMS, in-app). It operates as an event-driven microservice that consumes security events, determines recipients based on roles and preferences, renders appropriate templates, and delivers notifications through configured channels.

---

## 2. Problem Statement

WideField's IAM monitoring system detects security anomalies, policy violations, and system events that require immediate user attention. These events originate from multiple backend services (Rules Engine, User Service, Session Monitor, etc.) and must be delivered reliably to the right users through their preferred communication channels.

**Challenges:**
- Multiple backend services need notification capabilities
- Users have different roles and notification preferences
- Security alerts are time-critical and cannot be lost
- Template management should be owned by service teams
- System must scale with customer base and event volume
- Need complete audit trail for compliance

---

## 3. Solution Overview

The Notification Service acts as a centralized notification hub that:

1. **Consumes Events**: Listens to a Kafka topic for notification events from any backend service
2. **Determines Recipients**: Calls User Service API to fetch users based on roles and organization
3. **Renders Content**: Calls Template Service API to get channel-specific rendered content
4. **Routes Notifications**: Creates notification records per user per channel based on preferences
5. **Delivers Messages**: Sends notifications via email, SMS, and in-app channels
6. **Tracks Status**: Maintains complete audit trail and delivery status in database

---

## 4. System Context

```
┌──────────────────────────────────────────────────────────────────┐
│                      EXTERNAL SERVICES                            │
│                                                                    │
│  ┌─────────────┐  ┌─────────────┐  ┌──────────────┐            │
│  │    User     │  │  Template   │  │    Rules     │            │
│  │   Service   │  │   Service   │  │   Engine     │   ...      │
│  │   (API)     │  │   (API)     │  │  (Producer)  │            │
│  └─────────────┘  └─────────────┘  └──────┬───────┘            │
│         ▲                 ▲                 │                     │
│         │                 │                 │                     │
│    HTTP GET          HTTP POST      Publishes Events            │
│    (called by us)   (called by us)         │                     │
└─────────┼─────────────────┼─────────────────┼─────────────────────┘
          │                 │                 │
          │                 │                 ▼
          │                 │         ┌──────────────┐
          │                 │         │    Kafka     │
          │                 │         │    Broker    │
          │                 │         └──────┬───────┘
          │                 │                │
┌─────────┼─────────────────┼────────────────┼─────────────────────┐
│         │                 │                │                      │
│         │                 │                ▼                      │
│         │                 │    ┌────────────────────┐            │
│         │                 │    │  Event Consumer    │            │
│         │                 │    └─────────┬──────────┘            │
│         │                 │              │                        │
│         │                 │              ▼                        │
│         │                 │    ┌────────────────────┐            │
│         │                 └────│   Orchestrator     │            │
│         │                      │  (Business Logic)  │            │
│         └──────────────────────│  - Calls User API  │            │
│                                │  - Calls Tmpl API  │            │
│                                └─────────┬──────────┘            │
│                                          │                        │
│                              ┌───────────┼───────────┐           │
│                              │           │           │            │
│                              ▼           ▼           ▼            │
│                        ┌─────────┐ ┌─────────┐ ┌─────────┐      │
│                        │  Email  │ │   SMS   │ │ In-App  │      │
│                        │ Channel │ │ Channel │ │ Channel │      │
│                        └────┬────┘ └────┬────┘ └────┬────┘      │
│                             │           │           │            │
│                             ▼           ▼           ▼            │
│                        ┌─────────────────────────────┐           │
│                        │   PostgreSQL Database       │           │
│                        │  (Events, Notifications,    │           │
│                        │   Delivery Logs)            │           │
│                        └─────────────────────────────┘           │
│                                                                   │
│                    NOTIFICATION SERVICE                          │
└───────────────────────────────────────────────────────────────────┘
                             │
                             ▼
                     ┌───────────────┐
                     │   End Users   │
                     │ (Email, SMS,  │
                     │   In-App)     │
                     └───────────────┘
```

---

## 5. Key Components

### 5.1 External Dependencies

**User Service**
- **Purpose**: Manages user data, authentication, and preferences
- **API**: Provides endpoints to fetch users by organization and roles
- **Ownership**: WideField Backend Team

**Template Service**
- **Purpose**: Stores and renders notification templates
- **API**: Renders templates with dynamic data for specific channels
- **Ownership**: Individual service teams (each team manages their templates)

**Rules Engine / Other Services**
- **Purpose**: Detect security events and trigger notifications
- **Integration**: Publishes events to Kafka topic
- **Ownership**: WideField Security Team

### 5.2 Notification Service Components

**Event Consumer**
- Subscribes to Kafka topic: `notification-events`
- Validates event schema
- Stores events in database (immutable audit log)
- Forwards to Orchestrator

**Orchestrator**
- Core business logic coordinator
- Fetches recipient list from User Service
- Fetches rendered content from Template Service
- Determines channels per user preferences
- Creates notification records
- Queues for delivery

**Channel Senders** (Interface-based)
- Email Sender: Delivers via SMTP/SES (mocked in MVP)
- SMS Sender: Delivers via Twilio/SNS (mocked in MVP)
- In-App Sender: Stores in database + pushes via WebSocket (mocked in MVP)

**Repositories**
- Event Repository: Immutable event storage
- Notification Repository: Notification records and status
- Delivery Log Repository: Tracks delivery attempts

---

## 6. Key Features

### 6.1 Multi-Channel Delivery
- **Email**: Rich HTML templates with CTA buttons
- **SMS**: Short text messages for critical alerts
- **In-App**: Notification center with action links

### 6.2 Role-Based Notification
- Events specify target roles (e.g., "admin", "security_officer")
- User Service provides role-to-user mapping
- Supports both role-based and user-specific targeting

### 6.3 Severity Levels
- **CRITICAL**: Immediate delivery, highest priority (MVP respects user preferences)
- **HIGH**: Fast delivery, high priority
- **MEDIUM**: Standard delivery, medium priority
- **LOW**: Standard delivery, low priority

*Note: Preference bypassing for CRITICAL alerts is a planned future enhancement.*

### 6.4 User Preferences
- Channel selection: Array format `["email", "in-app"]`
- Managed in User Service
- Notification Service respects all user preferences in MVP

### 6.5 Template Ownership
- Each service team owns their templates
- Stored in centralized Template Service
- Notification Service renders with provided data

### 6.6 Audit Trail
- All events stored permanently
- All notifications tracked
- All delivery attempts logged
- Supports compliance requirements (SOC2, ISO 27001)

---

## 7. User Flows

### 7.1 Security Alert Flow

```
1. Rules Engine detects session hijacking
   ↓
2. Publishes event to Kafka:
   {
     "event_type": "security.session_hijacked",
     "severity": "CRITICAL",
     "template_id": "tmpl-session-hijack",
     "notify": {"roles": ["admin"], "users": ["affected-user-id"]},
     "template_data": {"detected_ip": "192.168.1.1", ...}
   }
   ↓
3. Notification Service consumes event
   ↓
4. Calls User Service: "Get all admins + affected user for org X"
   ↓
5. Calls Template Service: "Render template for email + in-app"
   ↓
6. Creates 6 notifications (3 users × 2 channels)
   ↓
7. Email Sender: Sends 3 emails
8. In-App Sender: Creates 3 in-app notifications
   ↓
9. Updates delivery status in database
   ↓
10. Users receive alerts via email and see in-app notification badge
```

### 7.2 User Management Event Flow

```
1. User Service adds user to admin group
   ↓
2. Publishes event to Kafka:
   {
     "event_type": "user.added_to_group",
     "severity": "MEDIUM",
     "template_id": "tmpl-user-added",
     "notify": {"users": ["affected-user", "group-owner"]},
     "template_data": {"group_name": "Org Admins", ...}
   }
   ↓
3. Notification Service processes
   ↓
4. Fetches 2 users with their preferences
5. Renders templates per channel
6. Delivers via preferred channels only
   ↓
7. Users notified per their preferences
```

---

## 8. Success Criteria

### 8.1 Functional Requirements
✅ Service consumes events from Kafka successfully  
✅ Events are stored in database for audit  
✅ Correct recipients identified based on roles  
✅ Templates rendered per channel correctly  
✅ Notifications delivered to all configured channels  
✅ Delivery status tracked in database  
✅ Failed deliveries are logged (future: retried)

### 8.2 Non-Functional Requirements
✅ Process events within 5 seconds (95th percentile)  
✅ Handle 100 events/second at peak  
✅ 99.9% delivery success rate  
✅ Zero data loss (events persisted before processing)  
✅ Complete audit trail for all notifications  
✅ Horizontally scalable architecture

### 8.3 MVP Success Criteria
✅ End-to-end flow working in Docker environment  
✅ Observable logs showing processing steps  
✅ Database populated with events, notifications, delivery logs  
✅ Mock delivery simulating all three channels  
✅ Comprehensive testing guide for stakeholders

---

## 9. Out of Scope (MVP)

The following features are excluded from MVP but planned for future phases:

❌ **Retry Logic**: Failed deliveries are logged but not auto-retried  
❌ **Dead Letter Queue**: No DLQ for repeatedly failed notifications  
❌ **Digest Notifications**: No batching of low-priority notifications  
❌ **User Preference UI**: Preferences managed in User Service only  
❌ **Notification Analytics**: No dashboard for delivery metrics  
❌ **A/B Testing**: No template variation testing  
❌ **Escalation Rules**: No automatic escalation on non-acknowledgment  
❌ **Webhook Channel**: No custom webhook delivery  
❌ **Rate Limiting**: No per-org rate limits  
❌ **Circuit Breakers**: No automatic service degradation

---

## 10. Future Considerations

### Phase 2: Reliability & Scale
- Implement retry logic with exponential backoff
- Add dead letter queue for failed deliveries
- Implement circuit breakers for external service calls
- Add rate limiting per organization
- Load testing and performance optimization

### Phase 3: Advanced Features
- Digest notifications (daily/weekly summaries)
- Escalation rules (if user doesn't acknowledge critical alert)
- Notification analytics dashboard
- A/B testing for templates
- Webhook channel for custom integrations

### Phase 4: Enterprise Features
- Multi-region deployment
- Slack/Teams integration
- Mobile push notifications
- Custom routing rules per organization
- White-label template customization

---

## 11. Assumptions & Constraints

### Assumptions
- User Service API is available and returns user data reliably (mocked in MVP)
- Template Service API is available and renders templates correctly (mocked in MVP)
- Kafka cluster is stable and highly available
- PostgreSQL is sufficient for MVP scale (< 1M notifications/day)
- Channel delivery providers will be integrated post-MVP (SMTP/SES for email, Twilio/SNS for SMS)

### Constraints
- Infrastructure: Docker Compose for MVP, Kubernetes for production
- Database: Single PostgreSQL instance for MVP
- External service mocks: All external APIs mocked for MVP testing

---

## 12. Appendix

### A. Glossary

- **Event**: A business occurrence that triggers a notification (e.g., security alert)
- **Notification**: A message delivered to a specific user via a specific channel
- **Channel**: A delivery mechanism (email, SMS, in-app)
- **Template**: A reusable message format with placeholders for dynamic data
- **Severity**: Priority level of an event (CRITICAL, HIGH, MEDIUM, LOW)
- **Recipient**: A user who should receive a notification
- **Delivery Log**: Record of a delivery attempt with status and timestamp

### B. References

- WideField Platform Architecture: [Internal Wiki]
- User Service API Documentation: [Confluence]
- Template Service API Documentation: [Confluence]
- Kafka Topic Schemas: [Schema Registry]

---

**Document Control**

| Version | Date | Author | Changes |
|---------|------|--------|---------|
| 1.0 | Nov 2025 | Engineering Team | Initial MVP specification |
